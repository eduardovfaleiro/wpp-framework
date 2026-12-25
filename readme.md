# wpp-framework

Uma biblioteca em Go para construir agentes de IA que conversam no WhatsApp. O agente importa o framework, define a própria personalidade e funções, e recebe pronto todo o resto: leitura das mensagens, debounce, filas e envio.

## O problema

Montar um agente que responde no WhatsApp de um cliente exige, hoje, refazer a mesma infraestrutura a cada projeto:

- juntar as mensagens picadas que a pessoa manda em sequência (debounce);
- criar filas para receber e processar as mensagens;
- criar filas para enviar as respostas em um ritmo que reduza o risco de banimento;
- não perder mensagens quando o programa cai;
- entender cada tipo de mensagem: texto, arquivo, citação, menção.

Quase nada disso é específico do cliente. O que muda de verdade é o agente: o que ele sabe, o que ele faz e como ele fala.

## Quem é quem

| Peça | Papel |
| --- | --- |
| **Motor** | Fala com o WhatsApp: gera os eventos e envia as mensagens. Hoje: [whatsmeow](https://github.com/tulir/whatsmeow). |
| **Framework** | Biblioteca com tudo o que se repete entre projetos. Não roda sozinha. |
| **Personalidade e funções** | O que é específico daquele agente: tom, conhecimento e ações. |
| **Agente (serviço)** | O programa que roda de fato. É construído com o framework, mais a personalidade, ligado a um motor. |

```text
┌───────── agente (serviço) ─────────┐
│                                    │
│   personalidade / funções          │       ┌─────────┐
│   ──────────────────────────       │ ◄───► │  motor  │ ◄───► WhatsApp
│   framework (biblioteca)           │       └─────────┘
│                                    │
└────────────────────────────────────┘
```

O motor é plugável: trocar de motor não deve exigir mudanças na personalidade do agente.

## Como usar

```bash
go get github.com/eduardovfaleiro/wpp-framework
```

O agente escreve uma função, a `reply`, e o framework a chama quando a pessoa termina de escrever:

```go
engine, err := whatsmeow.New(ctx, whatsmeow.Config{
	Session: "session.db", // dá acesso à conta: nunca publique este arquivo
	OnQR:    func(code string) { qrterminal.GenerateHalfBlock(code, qrterminal.L, os.Stdout) },
})
if err != nil {
	log.Fatal(err)
}

framework := wpp.New(engine, wpp.Config{})
framework.Run(ctx, func(ctx context.Context, messages []wpp.Message) (string, error) {
	return askMyAI(ctx, messages) // texto vazio = não responder
})
```

Três exemplos para rodar:

```bash
go run ./examples/basic     # no terminal, sem WhatsApp
go run ./examples/whatsapp  # no WhatsApp real; só responde na conversa com você mesmo e com TEST_PHONE
go run ./examples/ai        # o mesmo, com uma IA local pelo Ollama
```

## O caminho de uma mensagem

```text
WhatsApp ─► Store ─► fila da conversa ─► OnMessage ─► silêncio ─► reply ─► envio ─► WhatsApp
```

1. **Chegada:** a mensagem é guardada no `Store`, se houver um.
2. **Fila:** cada conversa, privada ou grupo, tem a própria. A ordem se mantém dentro da conversa, e uma conversa lenta não atrasa as outras.
3. **`OnMessage`** (opcional): o agente vê cada mensagem assim que ela chega e pode alterá-la. Serve para transcrever um áudio ou guardar o histórico.
4. **Silêncio:** o framework espera a pessoa terminar. "oi", "tudo bem?" e "vai fazer o que hoje?" chegam juntas à `reply`.
5. **`reply`:** o agente decide a resposta.
6. **Envio:** a conversa privada recebe na hora. Os grupos recebem um por vez, com uma pausa entre eles. Depois disso, as mensagens saem do `Store`.

Se a `reply` ou o envio falhar, o framework tenta de novo por cerca de 6 minutos. Depois desiste e registra o erro no log.

## Configuração

Tudo é opcional em `wpp.Config`:

| Campo | O que faz | Padrão |
| --- | --- | --- |
| `QuietTime` | Silêncio antes de responder | 5 s |
| `MaxWait` | Máximo de espera quando a conversa não para | 6 × `QuietTime` |
| `MinSendGap`, `MaxSendGap` | Pausa sorteada entre os envios nos grupos | 5 s a 8 s |
| `OnMessage` | Função chamada a cada mensagem que chega | nenhuma |
| `Store` | Onde guardar as mensagens até a resposta | só na memória |

## "Digitando..."

Chame `framework.Typing` dentro da `reply`, depois de decidir que vai responder. Ele se renova sozinho até o `stop`:

```go
stop := framework.Typing(ctx, messages[0].ChatID)
defer stop()
return askMyAI(ctx, messages)
```

## Arquivos

Para enviar, use `framework.SendDocument` dentro da `reply`. Enviar direto pelo motor também funciona, mas não respeita a pausa dos grupos nem tenta de novo.

Os arquivos recebidos não são baixados sozinhos. A mensagem traz o tipo, o nome e o tamanho em `msg.Media`, e o agente baixa se quiser, com `engine.Download`. O limite é de 64 MB, ajustável em `whatsmeow.Config`.

## Não perder mensagens

Sem um `Store`, as mensagens que esperam resposta se perdem se o programa cair. Com o Redis, elas são respondidas no próximo início:

```go
store, err := redis.New(ctx, redis.Config{Addr: "localhost:6379"})
if err != nil {
	log.Fatal(err)
}
framework := wpp.New(engine, wpp.Config{Store: store})
```

- Se o programa cair logo depois de enviar, a resposta pode sair **repetida**. Foi uma escolha: melhor repetir do que perder.
- O `OnMessage` também pode ser chamado de novo para a mesma mensagem. Use o `msg.ID` para não gravar duas vezes.
- As conversas ficam no Redis em texto puro até a resposta. Proteja o acesso a ele.

## Banimento

O whatsmeow não é um cliente oficial, e o WhatsApp pode banir o número. O ritmo de envio **reduz** o risco, mas não o elimina. Teste com um número que você possa perder e evite escrever para quem não procurou você.

## Ainda não tem

- reações, e nome e participantes do grupo;
- prioridade para quem chama o agente diretamente;
- outros motores, como o WAHA.

A comparação com o projeto que deu origem ao framework, incluindo o que ainda falta, está em [diferencas.md](diferencas.md).

A interface ainda pode mudar até a `v1.0.0`.
