# Verificar backup da fila sem restaurar

- `--check-snapshot ARQUIVO` valida o snapshot com o mesmo leitor da restauração.
- Não inicia HTTP, não grava dados e não exige configuração do servidor.
- Em sucesso imprime apenas a confirmação; em falha retorna 1 sem ecoar o conteúdo.
- Argumento ausente ou extra retorna 2. A inicialização normal continua igual.
