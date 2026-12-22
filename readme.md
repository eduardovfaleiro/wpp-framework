# wpp-framework

> Nome provisório. **Status:** fase de estudo e concepção, ainda sem código.

Uma biblioteca em Go para construir agentes de IA que conversam no WhatsApp. O agente importa o framework, define a própria personalidade e funções, e recebe pronto todo o resto: leitura das mensagens, debounce, filas e envio.

## O problema

Montar um agente que responde no WhatsApp de um cliente exige, hoje, refazer a mesma infraestrutura a cada projeto:

- juntar as mensagens picadas que a pessoa manda em sequência (debounce);
- criar filas para receber e processar as mensagens;
- criar filas para enviar as respostas em um ritmo que reduza o risco de banimento;
- decidir quais mensagens merecem resposta;
- ensinar ao agente o que é um chat, um grupo e cada tipo de mensagem.

Quase nada disso é específico do cliente. O que muda de verdade é o agente: o que ele sabe, o que ele faz e como ele fala.

## Quem é quem

| Peça | Papel |
| --- | --- |
| **Motor** | Fala com o WhatsApp: gera os eventos e envia as mensagens. Exemplo: WAHA. |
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

## O que o framework entrega pronto

- **Structs de mensagem:** texto, imagem, documento, áudio, reação, marcação de mensagem e outros eventos, como digitação.
- **Contexto do chat:** se é privado ou grupo, quem mandou a mensagem, nome e descrição do grupo.
- **Referência aos arquivos:** em qual chat o arquivo foi enviado, o horário e o caminho onde foi salvo.
- **Ponteiro de leitura:** até onde o agente já leu em cada conversa, para não processar de novo o que já foi lido.
- **Prompts base (MD):** textos que qualquer agente pode usar, explicando o que é um chat ou grupo, como a comunicação acontece ali e o formato das mensagens.
- **Debouncer e filas:** de entrada e de saída, genéricos.

## O caminho de uma mensagem

```text
WhatsApp ─► producer ─► Redis ─► consumer ─► filas (uma por conversa)
                                                      │
                                                      ▼
WhatsApp ◄─ dispatcher ◄─ Redis ◄─ agentes ◄─ debouncer (5s a 8s)
            (pistas)      (respostas)
```

1. **Recebimento:** o motor gera eventos, o producer grava no Redis e o consumer lê.
2. **Separação:** cada conversa, privada ou grupo, tem a própria fila. Isso mantém a ordem dentro da conversa e permite tratar conversas diferentes ao mesmo tempo.
3. **Debounce:** o debouncer espera de 5 a 8 segundos e agrupa as mensagens seguidas. "oi", "tudo bem?" e "vai fazer o que hoje?" viram uma lista só.
4. **Processamento:** o agente só lê as mensagens depois do debounce, já agrupadas, nunca uma por uma. Ele decide se vale a pena responder e, se valer, gera a resposta. Vários agentes trabalham de forma concorrente, cada um em uma conversa.
5. **Resposta:** volta ao Redis com o id do chat e a lista de mensagens, que podem ter texto ou arquivo.
6. **Envio:** o dispatcher distribui as respostas em pistas paralelas, com quantidade de pistas e intervalo entre mensagens configuráveis.

## Prioridade

Quem chama o agente diretamente passa na frente das conversas que ele apenas acompanha.

## Referência de escala

A ideia nasce de um projeto real, em que um agente acompanha cerca de 200 grupos ao mesmo tempo. O framework precisa dar conta de um cenário como esse.

## Fora do escopo

- **Ser um motor de WhatsApp.** O framework usa um motor existente.
- **Definir a personalidade do agente.** Isso é de cada projeto.
- **Garantir que não haverá banimento.** Controlar o ritmo de envio reduz o risco, mas não o elimina.

## Perguntas em aberto

Pontos para estudar e decidir antes de começar o desenvolvimento:

- [ ] **Motores:** além do WAHA, quais serão suportados? Qual vem primeiro?
- [ ] **Debounce em grupos:** juntar as mensagens por pessoa ou pela conversa inteira?
- [ ] **Ponteiro de leitura:** avança quando o agente lê ou só quando termina de processar? O que acontece se o programa cair no meio?
- [ ] **Concorrência:** quantas conversas podem ser processadas ao mesmo tempo?
- [ ] **Envio:** qual ritmo é seguro? O limite vale por número, por grupo ou pelos dois?
- [ ] **Histórico:** quanto da conversa é guardado e entregue ao agente?
