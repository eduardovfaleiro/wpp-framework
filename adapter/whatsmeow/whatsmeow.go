// Package whatsmeow liga o framework ao WhatsApp usando a biblioteca whatsmeow.
package whatsmeow

import (
	"context"
	"errors"
	"fmt"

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
}

// Engine recebe e envia mensagens do WhatsApp pelo whatsmeow.
type Engine struct {
	client *whatsmeow.Client
	onQR   func(code string)
}

// New abre a sessão. A conexão só começa em Listen.
func New(ctx context.Context, cfg Config) (*Engine, error) {
	device, err := openSession(ctx, cfg.Session)
	if err != nil {
		return nil, err
	}
	client := whatsmeow.NewClient(device, waLog.Stdout("WhatsApp", "WARN", true))
	return &Engine{client: client, onQR: cfg.OnQR}, nil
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

// Send envia uma mensagem de texto a um chat.
func (e *Engine) Send(ctx context.Context, chatID, text string) error {
	chat, err := types.ParseJID(chatID)
	if err != nil || chat.User == "" {
		return fmt.Errorf("%w: invalid chat ID %q", wpp.ErrSendRefused, chatID)
	}
	_, err = e.client.SendMessage(ctx, chat, &waE2E.Message{Conversation: proto.String(text)})
	if errors.Is(err, whatsmeow.ErrNotInGroup) || errors.Is(err, whatsmeow.ErrGroupNotFound) {
		return fmt.Errorf("%w: %w", wpp.ErrSendRefused, err)
	}
	return err
}

// Download devolve o conteúdo de um arquivo recebido.
func (e *Engine) Download(ctx context.Context, media *wpp.Media) ([]byte, error) {
	if media == nil || len(media.Payload) == 0 {
		return nil, errors.New("no file to download")
	}
	msg := &waE2E.Message{}
	if err := proto.Unmarshal(media.Payload, msg); err != nil {
		return nil, fmt.Errorf("read media payload: %w", err)
	}
	if inner := msg.GetDocumentWithCaptionMessage().GetMessage(); inner != nil {
		msg = inner
	}
	return e.client.DownloadAny(ctx, msg)
}
