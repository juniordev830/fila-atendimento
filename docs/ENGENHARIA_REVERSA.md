# Engenharia reversa e estudo — Fila de Atendimento

## Objetivo e fluxo

API de senhas, balcões, transições e relatórios. Queue concentra emissão e atendimento. queue_extensions.go acrescenta transições, durable.go adapta a persistência, e reports.go agrupa consultas e exportação detalhada; report_summary_csv.go reutiliza o resumo limitado e consistente para fornecer totais CSV sem identificadores de senhas ou guichês.

**Tecnologias identificadas** · Go.

**Revisão de referência** · `7325f316bb2c`.

## Mapa do código

| Caminho | Papel de leitura | Símbolos selecionados |
| --- | --- | --- |
| [batch.go](../batch.go) | Implementação | `Error`, `Unwrap`, `validDeskName`, `validateBatchAction`, `findBatchTicket`, `batchDeskOccupied`, `applyBatchAction`, `ApplyBatch`, `decodeBatchRequest` |
| [durable.go](../durable.go) | Implementação | `openDurableQueue`, `durableHandler` |
| [main.go](../main.go) | Ponto de leitura para entrada ou composição | `NewQueue`, `Issue`, `Call`, `Resolve`, `Snapshot`, `readObject`, `respond`, `badMethod`, `newHandler` |
| [queue_extensions.go](../queue_extensions.go) | Implementação | `validStatus`, `Cancel`, `Requeue`, `Transfer`, `Position`, `Stats`, `Page`, `ExportSnapshot`, `RestoreQueue` |
| [reports.go](../reports.go) | Implementação | `validateReportRange`, `reportTickets`, `Report`, `Desks`, `safeCSVCell`, `reportQuery`, `registerReportRoutes` |
| [security.go](../security.go) | Implementação | `validateBindAddress`, `isLoopbackHost`, `validateTLSConfig`, `secureHandler` |
| [storage.go](../storage.go) | Implementação | `SaveSnapshotFile`, `LoadSnapshotFile` |

## Configuração e referências

Ambiente e dependências: [go.mod](../go.mod).

Referências existentes: [docs/GUIA_DE_VALIDACAO.md](GUIA_DE_VALIDACAO.md).

## Roteiro de estudo e desenvolvimento

1. Comece pelo fluxo descrito acima e localize seus pontos de entrada no mapa. Acompanhe uma entrada válida até a transformação ou a resposta.
2. Abra um teste relacionado ao fluxo e descreva qual regra ele protege. Compare o tratamento esperado para entradas válidas, inválidas e nos limites.
3. Ao adicionar uma regra, determine qual módulo controla o dado e cubra o caso nesse nível. Em seguida, confira o efeito no comando, na API ou na interface de entrada.

**Pergunta de entrevista**

Como preservar ordem e estado se dois balcões tentarem chamar a mesma senha?

## Testes versionados

Arquivos para começar a leitura dos cenários de teste: [batch_test.go](../batch_test.go), [desk_validation_test.go](../desk_validation_test.go), [durable_test.go](../durable_test.go), [main_test.go](../main_test.go), [queue_extensions_test.go](../queue_extensions_test.go), [reports_test.go](../reports_test.go), [security_test.go](../security_test.go).

Os comandos e versões de runtime usados no CI ficam em [.github/workflows/ci.yml](../.github/workflows/ci.yml).

[Voltar ao README](../README.md).
