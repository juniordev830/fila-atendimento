# Roteiro de validação — Fila de Atendimento

O serviço Go mantém senhas e guichês em memória e expõe API HTTP local. Os módulos incluem `main.go`, `batch.go`, `reports.go`, `security.go`, `storage.go` e `queue_extensions.go`, com testes respectivos.

## Verificar

```bash
go test -race ./...
go run .
```

Em outra janela, consultar `http://127.0.0.1:8080` pelos exemplos documentados no README.

## Casos a proteger

- Senhas sequenciais e guichê já ocupado.
- Concorrência ao chamar a mesma senha, sem atendimento duplicado.
- Finalização vs ausência, histórico e emissão em lote.
- Falha de persistência, restauração parcial e relatório de fila vazia.
- CSV agregado: cinco status fixos, totais zerados, recortes inclusivos, filtro por guichê, validação de parâmetros e autenticação; nenhuma mutação do snapshot. O teste de pacote repete consultas via HTTP no binário extraído.
- JSON de requisição ou snapshot com campo duplicado/alias de caixa ou UTF-8 inválido: rejeição antes de aplicar mudanças, preservando a fila e o último snapshot.
- Cabeçalhos de segurança e limites de requisição no endpoint local.

## Evolução

Manter regras em domínio testável; antes de uso em atendimento real, configurar autenticação por perfil, durabilidade transacional e regras de proteção de dados. Não depender de uma única instância em memória para estado crítico.
