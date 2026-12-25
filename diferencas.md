| | Projeto original | Framework |
| --- | --- | --- |
| Fila | Redis Streams | na memória, com `Store` opcional |
| O que entra na fila | jobs com tipo | funções |
| Limite de trabalhos | 200 ao mesmo tempo | sem limite |
| Depois de uma queda | o Redis reentrega os jobs não confirmados | o `Store` devolve as mensagens sem resposta |
| Novas tentativas | 2 s, 5 s e 15 s | 2 s, 10 s, 1 min e 5 min |
| Se tudo falhar | fila de mortos | **falta**: registra no log e apaga |
| Falha da IA no privado | avisa a pessoa | tenta de novo |
| Falha do envio no privado | registra no log | tenta de novo |
| Silêncio antes de responder | 3 s no privado; o grupo tem regras próprias | 5 s em qualquer chat |
| Espera máxima no privado | não tem | 30 s |
| Pausa entre envios nos grupos | 15 a 17 s | 5 a 8 s |
| Conta desconectada | avisa | **falta** |
| Quem pode falar com o agente | lista de contatos no privado | **falta**: só nos exemplos |
| Limite de mensagens por contato | 10 por minuto no privado | **falta** |
| Nome e participantes do grupo | sim | **falta** |
| Avisos do grupo (entrada, mudança de nome) | sim | **falta** |
| Receber reações | sim | **falta** |
| Prioridade para quem chama o agente no grupo | sim | **falta** |
| Histórico antigo do WhatsApp | sim | **falta** |
| Onde a IA roda | na internet, pelo OpenRouter | no computador, pelo Ollama (exemplo) |
| Ferramentas da IA | sim | **falta** |
| Memória da conversa no privado | 40 falas, no Redis | 20 falas, na memória (exemplo) |
| Áudios, imagens e PDFs na IA | sim | **falta** |
| CI | sim | **falta** |
