# Fila de Atendimento — candidato 0.1.0

API local de senhas para pequenos balcões, em um único processo Linux amd64.
Licença do código autoral não declarada; não redistribua comercialmente sem
decisão e verificação de direitos pelo titular. O ZIP contém avisos da
versão exata do Go e dependências padrão vinculadas, não é uma nova licença.
O código não possui dependências de módulo externas.

## Construir e executar

Use Go 1.26.12 (go.mod), Python 3, filesystem com hard links e diretório de
destino existente. Na raiz do código:

    python3 scripts/package_local.py /tmp/fila-0.1.0.zip

Extraia em diretório novo, execute `sha256sum -c SHA256SUMS` e
`chmod 700 fila-atendimento`. O manifesto comprova integridade, não
autenticidade. Execute sem Go instalado; requer Linux amd64.
Use somente diretório privado separado para dados e credenciais:

    umask 077
    mkdir -p "$HOME/.fila-local"
    export QUEUE_FILE="$HOME/.fila-local/fila.json"
    export ADDR=127.0.0.1:9090
    export API_TOKEN="$(python3 -c 'import secrets; print(secrets.token_hex(32))')"
    ./fila-atendimento

Em outro terminal, com o mesmo token mantido em segredo, teste a rota
`/health` e a rota autenticada `/tickets` (GET consulta, POST emite).
Não exponha porta nem reutilize token; não há autorização por operador.

## Backup, atualização, retorno

Pare o processo, confira `./fila-atendimento --check-snapshot "$QUEUE_FILE"`
e copie os bytes para novo arquivo privado, sem sobrescrever backups.
O snapshot é JSON sem criptografia; não inclua dados pessoais em nomes de guichês.
Em reinícios configure `QUEUE_REQUIRE_EXISTING=1` para impedir criação
acidental de uma fila vazia. Antes de alterar versão, preserve executável,
avisos, snapshot íntegro e manifesto. Teste a nova versão em diretório
privado com uma cópia dos dados. Para retornar, pare o processo e execute
o binário anterior com snapshot compatível separado. Valide novamente;
`--check-snapshot BACKUP --against-current ATUAL` detecta redução da
sequência, mas não prova igualdade dos estados. Preserve todos os originais.
Não use mais de uma instância para o mesmo arquivo nem tente restaurar
sobre a fila em execução. Sem frontend, autenticação individual ou
validação de ambiente de produção. Distribuição comercial pendente.
