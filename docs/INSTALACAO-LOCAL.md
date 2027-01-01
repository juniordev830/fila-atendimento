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
A credencial é verificada antes da preparação do snapshot de escrita.
Escritas de navegador de outra origem retornam 403 sem modificar o estado,
mesmo no modo sem token. Sem token, o Host também precisa ser localhost ou
um endereço loopback; clientes curl locais continuam funcionando. Essas
barreiras não autenticam processos locais e não substituem Bearer ou TLS.
Para planilhas, `GET /reports/summary.csv` exporta apenas totais por status,
sem IDs ou nomes de guichês, com filtros opcionais de intervalo e guichê.
Os recortes pequenos podem revelar informações por inferência; não é anonimização.
Não exponha porta nem reutilize token; não há autorização por operador.

## Backup, atualização, retorno

Pare o processo, confira `./fila-atendimento --check-snapshot "$QUEUE_FILE"`
e copie os bytes para novo arquivo privado, sem sobrescrever backups.
Use snapshots como arquivos regulares; links simbólicos finais e arquivos
especiais são recusados antes de leitura ou substituição. O diretório pai
deve ser confiável, pois as verificações não impedem trocas adversariais
concorrentes do caminho. O snapshot é JSON sem criptografia; não inclua dados pessoais em nomes de guichês.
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

## Medição local de latência

Medição com o executável Linux amd64 compilado com Go 1.26.12, em
computador de nuvem, um único processo, HTTP serial em loopback, snapshot
persistente e senhas fictícias. Percentis e máximo em milissegundos:

| Operação | Amostras | p50 | p95 | Máximo |
|---|---:|---:|---:|---:|
| Emissão das primeiras 100 senhas | 100 | 0,94 | 3,17 | 4,21 |
| Consulta com 100 senhas | 30 | 0,71 | 3,18 | 4,40 |
| Emissão das senhas 101–1.000 | 900 | 1,25 | 2,77 | 12,88 |
| Consulta com 1.000 senhas | 30 | 0,57 | 0,87 | 1,38 |

O snapshot mediu 2.931 bytes com 100 senhas e 29.933 bytes com 1.000.
São resultados observados em uma execução isolada; não constituem teste
de carga concorrente, SLA, garantia de desempenho nem validação de produção.
