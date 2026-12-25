// Package whatsmeow liga o framework ao WhatsApp usando a biblioteca whatsmeow.
package whatsmeow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"

	wpp "github.com/eduardovfaleiro/wpp-framework"
)

// Não compila se Engine deixar de cumprir a interface.
var _ wpp.Engine = (*Engine)(nil)

// Config é o que o motor precisa para começar.
type Config struct {
	// Session é o arquivo SQLite que mantém a conta pareada. Quem tem este
	// arquivo consegue acessar a conta.
	Session string
	// OnQR recebe cada código de pareamento a mostrar. Só é chamada enquanto
	// não há conta pareada.
	OnQR func(code string)
	// MaxFileSize é o maior arquivo que Download aceita, em bytes (0 = 64 MB).
	// O arquivo vai inteiro para a memória, então o limite protege o programa.
	MaxFileSize uint64
}

const (
	defaultMaxFileSize = 64 << 20 // 64 MB
	// connectionWait é quanto esperar a conexão voltar antes de desistir.
	connectionWait = 30 * time.Second
)

var errNotConnected = errors.New("not connected to whatsapp")

// Engine recebe e envia mensagens do WhatsApp pelo whatsmeow.
type Engine struct {
	client      *whatsmeow.Client
	onQR        func(code string)
	maxFileSize uint64
}

// New abre a sessão. A conexão só começa em Listen.
func New(ctx context.Context, cfg Config) (*Engine, error) {
	device, err := openSession(ctx, cfg.Session)
	if err != nil {
		return nil, err
	}
	client := whatsmeow.NewClient(device, waLog.Stdout("WhatsApp", "WARN", true))
	maxFileSize := cmp.Or(cfg.MaxFileSize, defaultMaxFileSize)
	client.SetMediaHTTPClient(limitedHTTPClient(maxFileSize))
	return &Engine{client: client, onQR: cfg.OnQR, maxFileSize: maxFileSize}, nil
}

// Listen conecta, pareando antes se preciso, e chama handle a cada mensagem até
// ctx ser cancelado. Mensagens sem texto e sem arquivo suportado (reações,
// figurinhas, sincronizações internas) são ignoradas.
func (e *Engine) Listen(ctx context.Context, handle func(wpp.Message)) error {
	id := e.client.AddEventHandler(func(evt any) {
		msg, ok := evt.(*events.Message)
		if !ok {
			return
		}
		if m := e.toMessage(ctx, msg); m.Text != "" || m.Media != nil {
			handle(m)
		}
	})
	defer e.client.RemoveEventHandler(id)

	if err := e.connect(ctx); err != nil {
		return err
	}
	defer e.client.Disconnect()

	<-ctx.Done()
	return ctx.Err()
}

func (e *Engine) connect(ctx context.Context) error {
	if e.client.Store.ID != nil { // já pareado
		return e.client.Connect()
	}
	if e.onQR == nil {
		return errors.New("no account paired and Config.OnQR is not set")
	}

	qr, err := e.client.GetQRChannel(ctx)
	if err != nil {
		return err
	}
	if err := e.client.Connect(); err != nil {
		return err
	}
	if err := e.pair(ctx, qr); err != nil {
		e.client.Disconnect()
		return err
	}
	return nil
}

// pair mostra os códigos de pareamento até um deles ser escaneado.
func (e *Engine) pair(ctx context.Context, qr <-chan whatsmeow.QRChannelItem) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case item, ok := <-qr:
			switch {
			case !ok:
				return errors.New("pairing ended before the code was scanned")
			case item.Event == whatsmeow.QRChannelEventCode:
				e.onQR(item.Code)
			case item == whatsmeow.QRChannelSuccess:
				return nil
			case item.Error != nil:
				return fmt.Errorf("pairing: %w", item.Error)
			default:
				return fmt.Errorf("pairing: %s", item.Event)
			}
		}
	}
}

// SendText envia uma mensagem de texto a um chat.
func (e *Engine) SendText(ctx context.Context, chatID, text string) error {
	chat, err := parseChat(chatID)
	if err != nil {
		return err
	}
	return e.send(ctx, chat, &waE2E.Message{Conversation: proto.String(text)})
}

// SendDocument envia um arquivo com uma legenda, que pode ser vazia. O tipo do
// arquivo vem da extensão de fileName.
func (e *Engine) SendDocument(ctx context.Context, chatID, fileName string, data []byte, caption string) error {
	chat, err := parseChat(chatID)
	if err != nil {
		return err
	}
	if !e.client.WaitForConnection(connectionWait) {
		return errNotConnected
	}
	// O arquivo sobe primeiro; a mensagem só aponta para ele.
	upload, err := e.client.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return fmt.Errorf("upload document: %w", err)
	}
	return e.send(ctx, chat, &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		URL:           proto.String(upload.URL),
		DirectPath:    proto.String(upload.DirectPath),
		MediaKey:      upload.MediaKey,
		FileEncSHA256: upload.FileEncSHA256,
		FileSHA256:    upload.FileSHA256,
		FileLength:    proto.Uint64(upload.FileLength),
		Mimetype:      proto.String(mimeType(fileName)),
		FileName:      proto.String(fileName),
		Title:         proto.String(fileName),
		Caption:       proto.String(caption),
	}})
}

// SetTyping liga ou desliga o "digitando..." do chat. Não espera a conexão voltar: um
// aviso atrasado não serve para nada.
func (e *Engine) SetTyping(ctx context.Context, chatID string, typing bool) error {
	chat, err := parseChat(chatID)
	if err != nil {
		return err
	}
	state := types.ChatPresencePaused
	if typing {
		state = types.ChatPresenceComposing
	}
	return e.client.SendChatPresence(ctx, chat, state, types.ChatPresenceMediaText)
}

// mimeType descobre o tipo do arquivo pela extensão.
func mimeType(fileName string) string {
	return cmp.Or(mime.TypeByExtension(filepath.Ext(fileName)), "application/octet-stream")
}

func parseChat(chatID string) (types.JID, error) {
	chat, err := types.ParseJID(chatID)
	if err != nil || chat.User == "" {
		return types.JID{}, fmt.Errorf("%w: invalid chat ID %q", wpp.ErrSendRefused, chatID)
	}
	return chat, nil
}

func (e *Engine) send(ctx context.Context, chat types.JID, msg *waE2E.Message) error {
	if !e.client.WaitForConnection(connectionWait) {
		return errNotConnected
	}
	_, err := e.client.SendMessage(ctx, chat, msg)
	if errors.Is(err, whatsmeow.ErrNotInGroup) || errors.Is(err, whatsmeow.ErrGroupNotFound) {
		return fmt.Errorf("%w: %w", wpp.ErrSendRefused, err)
	}
	return err
}

// Download devolve o conteúdo de um arquivo recebido, ou wpp.ErrFileTooLarge se
// ele passar de Config.MaxFileSize.
func (e *Engine) Download(ctx context.Context, media *wpp.Media) ([]byte, error) {
	if media == nil || len(media.Payload) == 0 {
		return nil, errors.New("no file to download")
	}
	if media.Size > e.maxFileSize {
		return nil, fmt.Errorf("%w: %d bytes", wpp.ErrFileTooLarge, media.Size)
	}
	msg := &waE2E.Message{}
	if err := proto.Unmarshal(media.Payload, msg); err != nil {
		return nil, fmt.Errorf("read media payload: %w", err)
	}
	if inner := msg.GetDocumentWithCaptionMessage().GetMessage(); inner != nil {
		msg = inner
	}
	if !e.client.WaitForConnection(connectionWait) {
		return nil, errNotConnected
	}
	data, err := e.client.DownloadAny(ctx, msg)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return nil, fmt.Errorf("%w: more than the declared %d bytes", wpp.ErrFileTooLarge, media.Size)
	}
	return data, err
}
