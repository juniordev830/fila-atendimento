# Fila de Atendimento

**Navegação** · [Funcionalidades](#funcionalidades) · [Executar](#executar) · [Validacao](#validacao) · [Código e estudo](docs/ENGENHARIA_REVERSA.md)

MVP de senhas para pequenos balcoes de atendimento, implementado em **Go 1.26.12**, apenas com a biblioteca padrao.

## Funcionalidades

- Emite senhas sequenciais por ordem de chegada.
- Chama a primeira senha em espera para um guiche informado.
- Nao permite que uma senha seja atendida em dois guiches, nem que o mesmo guiche abra dois atendimentos simultaneos.
- Finaliza o atendimento ou registra ausencia, com historico consultavel em memoria.
- API HTTP JSON, validacao de metodos e testes concorrentes.

## Arquitetura e fluxo local

```mermaid
flowchart TD
    client(["Cliente HTTP"])
    subgraph interface ["Interface HTTP"]
        auth("Host local sem token + Bearer<br/>security.go")
        browser("Proteção de origem do navegador<br/>security.go")
        api("Rotas HTTP<br/>main.go + queue_extensions.go")
        reports("Relatórios e totais<br/>reports.go + report_summary_csv.go")
        strict("Validação JSON estrita<br/>strict_json.go")
        api -->|"valida corpos JSON"| strict
        api -->|"registra consultas"| reports
    end
    subgraph domain ["Domínio"]
        queue("Fila e senhas<br/>main.go")
    end
    subgraph persistence ["Persistência opcional"]
        durable("Cópia de trabalho<br/>durable.go")
        storage("Leitura e gravação<br/>storage.go")
        file[("Snapshot JSON")]
        durable -->|"salva antes de publicar"| storage
        storage <-->|"lê e grava"| file
        storage -->|"valida snapshots"| strict
    end
    client -->|"envia requisições"| auth
    auth -->|"autorização válida"| browser
    browser -->|"leituras / modo em memória"| api
    browser -->|"POST permitido no modo persistente"| durable
    durable -->|"executa rota sobre cópia privada"| api
    reports -->|"consulta sem alterar"| queue
    api -->|"opera na fila atual ou na cópia"| queue
    durable -->|"gravação bem-sucedida: publica"| queue
    classDef interfaceCard fill:#e5eeff,stroke:#6076a0,color:#172640
    classDef domainCard fill:#e1f3e9,stroke:#527d68,color:#173626
    classDef persistCard fill:#faeedf,stroke:#946f4d,color:#402b19
    classDef externalCard fill:#f6e6f2,stroke:#8b6486,color:#3d243b
    class auth,browser,api,reports,strict interfaceCard
    class queue domainCard
    class durable,storage,file persistCard
    class client externalCard
    style interface fill:#dbe7fb,stroke:#6076a0,color:#172640,rx:12,ry:12
    style domain fill:#d6ecdf,stroke:#527d68,color:#173626,rx:12,ry:12
    style persistence fill:#f5e3cf,stroke:#946f4d,color:#402b19,rx:12,ry:12
    linkStyle default stroke:#766997,stroke-width:1.6px
```

**Código por componente:** [interface HTTP](main.go), [rotas avançadas](queue_extensions.go) e [relatórios](reports.go) ·
[domínio da fila](main.go) · [coordenação do modo persistente](durable.go)
e [armazenamento JSON](storage.go) · [validação JSON estrita](strict_json.go).

A [API HTTP](main.go) emite, chama e encerra senhas; os
[relatórios](reports.go) leem a fila sem alterá-la. Com `QUEUE_FILE`,
o [modo persistente](durable.go) aplica as alterações a uma cópia.
Uma alteração só chega à fila ativa depois que o
[arquivo JSON](storage.go) é gravado com sucesso. Esse arquivo também
permite restaurar o estado no reinício. Sem essa configuração, a fila
ativa fica em memória; checkpoints manuais continuam possíveis.

## Executar

Use a versão do Go declarada em [go.mod](go.mod). O ponto de entrada é
`main.go`; `durable.go` e `storage.go` organizam a persistência local.

### Primeiro atendimento em uma fila descartável

Na raiz do projeto, abra um servidor de demonstração separado, apenas no
seu computador. O subshell não usa o arquivo, o token ou os certificados
da sua configuração habitual; as senhas ficam só na memória:

```bash
(
  unset QUEUE_FILE QUEUE_REQUIRE_EXISTING API_TOKEN TLS_CERT_FILE TLS_KEY_FILE
  ADDR=127.0.0.1:9090 go run .
)
```

Em outro terminal, use uma instância recém-iniciada e execute na ordem:

```bash
curl -fsS -X POST http://127.0.0.1:9090/tickets
curl -fsS -X POST http://127.0.0.1:9090/tickets
curl -fsS -X POST http://127.0.0.1:9090/call -H 'Content-Type: application/json' -d '{"desk":"guiche-1"}'
curl -fsS -X POST http://127.0.0.1:9090/resolve -H 'Content-Type: application/json' -d '{"id":1,"status":"completed","expected_desk":"guiche-1"}'
curl -fsS http://127.0.0.1:9090/tickets
```

A consulta final mostra a senha **1** como `completed` no
`guiche-1` e a senha **2** ainda como `waiting`. Pare o servidor com
**Ctrl+C** para descartar a fila. Para executar fora da demonstração,
`go run .` usa `http://127.0.0.1:8080` por padrão; `ADDR` muda o endereço.

Em `/resolve`, status permitido: `completed` ou `absent`. Envie opcionalmente
`"expected_desk":"guiche-1"` para confirmar que a senha ainda está no guichê
exibido antes de encerrar. Se ela tiver sido transferida para outro guichê,
a API retorna HTTP 409 sem mudar a fila. O nome usa a mesma validação de
`/call`; um nome inválido retorna HTTP 400. Sem esse campo, o comportamento
anterior permanece igual.

Nomes de guichê em `/call` e `/transfer` são normalizados (espaços nas extremidades removidos) e devem conter **1 a 64 caracteres Unicode, sem caracteres de controle**. A validação é a mesma das operações em lote: nomes inválidos retornam HTTP 400 sem chamar ou transferir senhas. Conflitos legítimos de ocupação continuam retornando 409. Objetos JSON de entrada são limitados a **2.048 bytes**, com rejeição explícita de qualquer conteúdo excedente (incluindo espaços após o objeto); requisições recusadas não modificam a fila. As operações com JSON (individuais e em lote) recusam campos duplicados, inclusive variações de maiúsculas/minúsculas do mesmo campo, e UTF-8 inválido antes de aplicar mudanças. A checagem também rejeita escapes Unicode surrogate isolados ou pares inválidos em requisições e snapshots, antes que o decodificador Go substitua dados por U+FFFD. Pares de escapes válidos, barras escapadas e o caractere U+FFFD legítimo continuam suportados. Snapshots legados com escapes inválidos precisam ser revisados antes de restaurar; o original não é sobrescrito.

## Pacote de avaliação local (0.1.0)

O [guia de instalação](docs/INSTALACAO-LOCAL.md) descreve o ZIP executável Linux amd64, hashes, avisos do Go, recuperação e retorno de versão. O CI monta duas cópias idênticas e executa uma fila fictícia a partir do ZIP extraído. Nenhum snapshot, segredo ou dado de cliente é incluído. Consulte o [histórico](CHANGELOG.md). A licença autoral não está declarada; a redistribuição comercial depende da decisão do titular.

## Validacao

```bash
go test -race ./...
go vet ./...
```

O workflow CI executa os dois comandos em PRs. A verificacao de concorrencia usa mutex no mesmo processo.

## Limites

- **Modo padrao em memoria**: reiniciar perde as senhas. Para persistencia local transacional por requisicao, configure `QUEUE_FILE` conforme abaixo. Nao ha suporte a multiplos processos no mesmo arquivo.
- **Autenticacao opcional**: sem API_TOKEN, o servidor so pode escutar em loopback; com token, todas as rotas exceto GET /health exigem Bearer. Para bind fora de loopback, configure o par TLS_CERT_FILE e TLS_KEY_FILE.
- Nao ha garantia de exclusao mutua entre *multiplos processos*. Usar um processo unico nesta primeira versao.
- Ainda nao possui HTMX, frontend ou painel de atendimento.


## Operacoes avancadas

A API oferece cancelamento de senhas ainda nao chamadas, devolucao de uma senha chamada para a fila, transferencia atomica entre guiches, posicao na fila, indicadores e paginacao com limite de 100 itens. Os comandos abaixo são exemplos independentes no endereço padrão. Ajuste os IDs ao estado da sua fila: a transferência, por exemplo, só funciona para uma senha em atendimento, não para a senha já concluída na demonstração.

```bash
# Consultar estatisticas e guiches ativos
curl http://127.0.0.1:8080/stats

# Filtrar senhas e limitar o volume de resposta
curl 'http://127.0.0.1:8080/tickets/search?status=waiting&offset=0&limit=20'

# Consultar posicao de uma senha ainda aguardando
curl 'http://127.0.0.1:8080/tickets/position?id=2'
curl 'http://127.0.0.1:8080/tickets/2'

# Cancelar uma senha em espera
curl -X POST http://127.0.0.1:8080/cancel \
  -H 'Content-Type: application/json' -d '{"id":2}'

# Transferir atendimento ativo de um guiche a outro, se livre
curl -X POST http://127.0.0.1:8080/transfer \
  -H 'Content-Type: application/json' \
  -d '{"id":1,"source":"guiche-1","destination":"guiche-2"}'

# Devolver senha chamada para a fila, liberando o guiche
curl -X POST http://127.0.0.1:8080/requeue \
  -H 'Content-Type: application/json' -d '{"id":1,"expected_desk":"guiche-2"}'

# Exportar snapshot versionado (nao inclui dados pessoais)
curl --fail http://127.0.0.1:8080/export -o backup-novo.json
```

Em `GET /tickets/search`, use `desk=guiche-1` para consultar somente as senhas
do guichê atual, combinando com `status`. O filtro é aplicado antes de
`offset` e `limit`; a comparação distingue maiúsculas e minúsculas e ignora
espaços nas pontas. Omitir `desk` mantém a consulta anterior; um guichê
vazio, inválido ou repetido é recusado. Consultas com codificação de URL inválida
também retornam HTTP 400, em vez de ignorar silenciosamente filtros. Em
`GET /tickets/position`, informe um único `id` decimal positivo, sem zeros à
esquerda ou parâmetros extras.

Em `POST /requeue`, envie `expected_desk` com o guichê exibido no início da operação. Se a senha já estiver em outro guichê, a API responde HTTP 409 sem alterar a fila. Um nome inválido retorna HTTP 400. Clientes antigos que enviam apenas `id` mantêm o comportamento anterior.

Se o snapshot exceder **5 MiB**, `GET /export` retorna HTTP 422 em vez de
entregar um arquivo que não pode ser restaurado. Isso não muda a fila.
Valide o arquivo novo antes de substituir um backup anterior.

O metodo Go `RestoreQueue([]byte)` restaura um snapshot validado (versao 1), preservando a sequencia de senhas e impedindo guiches ativos duplicados. A importacao nao e disponibilizada por HTTP: ela deve ser integrada apenas a um procedimento administrativo controlado. Sem `QUEUE_FILE`, o snapshot é manual e a memória é a fonte de verdade. Com `QUEUE_FILE`, alterações confirmadas são persistidas conforme descrito em [Persistência automática e recuperação](#persistencia-automatica-e-recuperacao), sem expor importação por HTTP.

### Invariantes e seguranca

- Um guiche nao pode atender duas senhas simultaneamente.
- Senhas concluidas, ausentes ou canceladas nao podem ser chamadas novamente.
- Transferencias, cancelamentos e devolucoes usam a mesma exclusao mutua da fila.
- Identificadores de senhas nunca sao reutilizados; a paginacao e limitada a 100 registros.
- Snapshot rejeita IDs fora de ordem, estados invalidos, guiches ativos duplicados, guichês fora do limite de caracteres, campos inesperados ou duplicados (inclusive variações de caixa), UTF-8 inválido e arquivos acima de 5 MiB. Um snapshot ambíguo nunca é usado para recuperar a fila. Senhas aguardando ou canceladas não podem ocupar guichês; atendimentos chamados e concluídos precisam ter guichê válido.
- Endpoints de escrita exigem Bearer quando API_TOKEN estiver configurado; sem token, o servidor so aceita escuta em loopback.
- Para multiplas instancias, persistencia transacional e coordenacao distribuida ainda sao necessarias.

Os testes cobrem transicoes de estado, concorrencia com detector de race, snapshots corrompidos, paginacao, HTTP e isolamento de guiches.


## Autenticacao opcional e exposicao de rede

Por padrao, a API continua sem autenticacao somente em loopback. Quando `API_TOKEN` for configurado, use um segredo aleatorio com pelo menos 32 caracteres e diversidade de caracteres. Gere-o com `openssl rand -hex 32` e mantenha-o fora do Git. Para desenvolvimento local com autenticacao, configure o token no ambiente e mantenha o endereco padrao.

```bash
go run .
# Em outro terminal com API_TOKEN configurado:
curl -H "Authorization: Bearer ${API_TOKEN}" http://127.0.0.1:8080/stats
```

Para atender outros dispositivos, configure `API_TOKEN` e use um certificado valido para o nome de host usado pelos clientes.

```bash
ADDR=0.0.0.0:8080 TLS_CERT_FILE=/caminho/cert.pem TLS_KEY_FILE=/caminho/chave.pem go run .
```

Com token configurado, todas as rotas exceto `GET /health` exigem o cabecalho `Authorization: Bearer <token>`. Credenciais incorretas recebem HTTP 401 e `WWW-Authenticate: Bearer`. O token nao aparece em logs nem respostas. A comparacao utiliza `crypto/subtle`. A autenticacao ocorre antes de adquirir o bloqueio de escrita ou serializar a fila persistida: requisicoes sem credencial, incorretas ou com cabecalhos duplicados recebem 401 mesmo se o snapshot estiver indisponivel.

Fora de loopback, configure `API_TOKEN`, `TLS_CERT_FILE` e `TLS_KEY_FILE`. Quando um proxy reverso confiavel na mesma maquina termina HTTPS, mantenha `ADDR=127.0.0.1:8080` e configure `API_TOKEN` também.

### Proteção contra escritas de outra origem

Em ambos os modos (memória e persistência), requisições de escrita do
navegador vindas de outra origem retornam **HTTP 403**, sem emitir senhas,
consumir IDs ou salvar snapshots. A API usa
[`http.CrossOriginProtection`](https://pkg.go.dev/net/http#CrossOriginProtection)
do próprio Go, verificando `Sec-Fetch-Site` ou `Origin` antes da operação de
fila e após uma eventual autenticação Bearer. Isso protege inclusive a
demonstração local contra requisições de páginas de outros sites.
Requisições no mesmo contexto de origem e clientes CLI sem esses cabeçalhos
continuam funcionando; consultas seguras não são bloqueadas por essa
verificação. O executável sem `API_TOKEN` também recusa nomes não loopback
no cabeçalho `Host`, reduzindo o risco de DNS rebinding. Use `localhost`
ou um endereço loopback explícito. Clientes com nomes personalizados
precisam configurar o token.

Essa proteção não autentica processos locais, não impede falsificação
dos cabeçalhos por clientes não navegador e não substitui Bearer, TLS
ou controle de acesso. Um proxy confiável deve preservar o Host original
para a checagem de origem em navegadores sem Fetch Metadata. Não configure
exceções de origem para expor a demonstração.



## Checkpoints locais (biblioteca Go)

A fila disponibiliza `q.SaveSnapshotFile("queue.json")` e `LoadSnapshotFile("queue.json")` para backup e recuperacao explicitos. O arquivo e criado com permissoes `0600`, escrito em arquivo temporario, sincronizado e substituido por renomeacao atomica. O carregamento limita a leitura a 5 MiB e valida os invariantes antes de devolver uma fila utilizavel.

**Importante:** sem `QUEUE_FILE`, checkpoints continuam manuais. Com `QUEUE_FILE`, o servidor usa a mesma rotina de arquivo, mas grava cada POST valido antes de confirmar a operacao e publicar o novo estado. O formato nao oferece coordenacao entre multiplos processos nem auditoria historica; autenticacao individual e hospedagem segura permanecem necessarias.

## Persistencia automatica e recuperacao

Configure `QUEUE_FILE` para habilitar gravacao atomica **antes da resposta HTTP de sucesso** em cada operacao de escrita. A aplicacao restaura senhas em espera e em atendimento, seus guiches e o proximo numero de senha ao reiniciar:

```bash
# O diretorio data/ deve existir e ser privado.
mkdir -p data
QUEUE_FILE=./data/fila.json go run .
```

- Na primeira inicializacao, o arquivo e criado com permissao `0600` e fila vazia; em reinicios, a mesma fila e recuperada.
- Por padrão, um arquivo ausente cria uma fila vazia. Arquivos corrompidos ou inacessíveis impedem a inicialização.
- Use arquivos regulares para snapshots: links simbólicos finais (mesmo quebrados), diretórios e arquivos especiais são recusados antes de leitura ou substituição. O diretório pai deve ser privado e confiável; a verificação não protege contra troca adversarial do caminho durante a operação.
- Depois de criar e conferir o primeiro snapshot, configure `QUEUE_REQUIRE_EXISTING=1` nos reinícios. Se o arquivo sumir (por exemplo, por volume não montado ou caminho errado), o servidor não inicia nem cria uma fila nova. Esse modo exige `QUEUE_FILE`. Use `0` ou deixe a variável ausente apenas quando quiser manter o comportamento padrão.
- POSTs são processados sequencialmente sobre uma cópia isolada. Apenas operações que alteram a fila gravam o snapshot. Se essa gravação falhar, a API responde **503** sem publicar a cópia em memória; pedidos inválidos não são persistidos.
- O modo `dry_run` de lotes não altera senhas, não consome IDs e não grava o snapshot.
- Para backup, copie `data/fila.json` para local privado; para restaurar, pare o servidor e substitua o arquivo pelo backup validado antes de iniciar novamente. O JSON salvo e um snapshot completo, sem nomes ou documentos de clientes.
- Antes de restaurar um backup, rode `go run . --check-snapshot caminho/backup.json`. O comando só valida o arquivo, não inicia o servidor nem altera a fila. Veja a [especificação](docs/specs/verificar-backup.md).
- Se o snapshot atual ainda estiver íntegro, com o servidor parado, compare o backup da mesma fila com `go run . --check-snapshot caminho/backup.json --against-current data/fila.json`. Um backup com sequência menor é recusado sem alterar arquivos. Isso não compara os estados completos nem substitui um procedimento de recuperação. Veja os [critérios de comparação](docs/specs/comparar-sequencia-backup.md).
- Use **apenas uma instancia do servidor por arquivo**. Nao ha travamento entre processos, replicacao, recuperacao de disco corrompido ou armazenamento em banco de dados. Arquivos precisam ficar em volume persistente, com permissao restrita e backups fora do host.
- Para acesso pela rede, configure `API_TOKEN`, HTTPS via proxy reverso e controles de operadores; um token compartilhado nao constitui autorizacao individual.

### Conferir um reinício sem tocar na fila habitual

Na raiz do clone, execute em Bash (requer `curl` e porta local 9091 livre).
O guia usa um diretório temporário e encerra cada processo antes de abrir o
mesmo arquivo novamente:

```bash
(
  set -e
  unset API_TOKEN TLS_CERT_FILE TLS_KEY_FILE
  demo=$(mktemp -d)
  pid=
  trap 'if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || :; wait "$pid" || :; fi; rm -rf "$demo"' EXIT
  export ADDR=127.0.0.1:9091 QUEUE_FILE="$demo/fila.json"
  url=http://$ADDR
  if curl -sS --max-time 1 "$url/health" >/dev/null 2>&1; then
    echo "A porta 9091 já responde a HTTP; escolha outra porta para o exemplo." >&2
    exit 1
  fi
  go build -o "$demo/fila" .
  iniciar() {
    QUEUE_REQUIRE_EXISTING="$1" "$demo/fila" >"$demo/servidor.log" 2>&1 &
    pid=$!
    for tentativa in {1..40}; do
      kill -0 "$pid" 2>/dev/null || break
      if curl -fsS --max-time 1 "$url/health" >/dev/null 2>&1; then return; fi
      sleep 0.1
    done
    cat "$demo/servidor.log" >&2
    return 1
  }
  iniciar 0
  curl -fsS -X POST "$url/tickets"
  curl -fsS -X POST "$url/call" -H 'Content-Type: application/json' -d '{"desk":"demo"}'
  kill "$pid"
  wait "$pid" || :
  pid=
  iniciar 1
  curl -fsS "$url/tickets/1"
  curl -fsS -X POST "$url/tickets"
)
```

Depois do reinício, a senha 1 ainda está em atendimento (`called`) no guichê
`demo`. A nova senha recebe o número 2. Com o modo estrito, a segunda
inicialização falha em vez de criar outra fila se o snapshot estiver ausente.

Na emissão individual, com ou sem persistência, quando a sequência chega
ao limite numérico, a operação retorna HTTP 503 com o motivo e preserva
a fila. No modo persistente, também preserva o último snapshot recuperável.
O servidor não reinicia a numeração. Isso não altera o
formato de backup nem o limite de um processo por arquivo.

## Relatorios operacionais (HTTP)

Os relatorios analisam o **estado atual** das senhas, sem coletar dados pessoais ou inventar duracoes de atendimento. O mesmo mecanismo de Bearer protege todas as rotas quando `API_TOKEN` esta configurado.

```bash
# Resumo de status e taxa de conclusao, por intervalo de IDs
curl 'http://127.0.0.1:8080/reports/summary?from_id=1&to_id=100'

# Volume por guiche, com paginacao ordenada
curl 'http://127.0.0.1:8080/reports/desks?offset=0&limit=20'

# CSV agregado sem identificadores de senhas ou guichês
curl 'http://127.0.0.1:8080/reports/summary.csv?from_id=1&to_id=100&desk=A' -o fila-resumo.csv

# Exportacao CSV de senhas concluidas no guiche A dentro do intervalo
curl 'http://127.0.0.1:8080/reports/export.csv?from_id=1&to_id=100&status=completed&desk=A' -o fila.csv
```

- `from_id` e `to_id` sao opcionais, inclusivos e devem ser inteiros positivos com `from_id <= to_id`.
- `/reports/desks` aceita `offset >= 0` e `1 <= limit <= 100`; os demais relatorios rejeitam parametros desconhecidos.
  A ordem padrão é por nome (`sort=desk`). Para ver primeiro os guichês com
  mais senhas no intervalo consultado, use `sort=total`; empates são resolvidos
  pelo nome. A ordenação acontece antes de aplicar `offset` e `limit`.
  Para priorizar guichês pelo número de ausências, use `sort=absent`.
  O recorte considera o último guichê associado à senha e ordena antes da
  paginação, com desempate pelo nome.
- `GET /reports/summary.csv` fornece apenas `status,count`, com cinco linhas em ordem fixa, incluindo totais zero. Aceita `from_id`, `to_id` e `desk`, sem ecoar os filtros ou identificadores; usa a mesma cópia consistente e limite do resumo JSON. Não aceita `status` nem paginação. Sem correspondência, todos os totais são zero. Corresponde ao estado atual, não ao histórico; agregação reduz a exposição, mas não garante anonimato em recortes pequenos.
- O CSV detalhado aceita um `status` opcional: `waiting`, `called`, `completed`, `absent` ou `cancelled`. Combine com o intervalo de IDs; sem correspondencias o CSV retorna apenas o cabecalho. Sem o filtro, exporta todos os status.
- O CSV também aceita um único `desk`. Compara o guichê registrado no estado atual da senha, sem consultar o histórico de transferências. A comparação é exata (inclusive maiúsculas e minúsculas) após remover espaços das pontas. Guichê vazio ou inválido retorna HTTP 400. O filtro pode ser combinado com `status` e o intervalo.
- No maximo **10.000 senhas** podem ser processadas em cada relatorio. O CSV aplica esse limite ao intervalo antes dos filtros de status e guichê e retorna HTTP 422 se ele for excedido.
- O resumo também aceita `desk` com as mesmas regras de comparação do CSV, combinado com o intervalo de IDs. Os totais e a taxa consideram só as senhas do guichê selecionado. Guichê sem senhas retorna totais zerados. O limite de 10.000 senhas é aplicado antes do filtro.
- Acrescente `counts_only=true` ao resumo para compartilhar somente contagens, taxa de conclusão e quantidade de guichês ativos, sem IDs nem nomes de guichês. Filtros e limites continuam iguais; omitir a opção ou usar `false` preserva a saída anterior.
- O resumo calcula `completion_percent = completed / (completed + absent) * 100`. Senhas aguardando, em atendimento ou canceladas nao entram no denominador.
- O relatorio por guiche conta apenas senhas `called`, `completed` e `absent`, agrupadas pelo ultimo guiche registrado. Nao representa uma trilha historica de transferencias.
- O CSV usa `encoding/csv` e protege identificadores de guiche iniciados por caracteres de formula para evitar execucao acidental em planilhas.
- As leituras fazem copia consistente sob mutex e executam agregacoes fora da regiao critica; nao bloqueiam a fila durante a serializacao CSV.
- Sem `QUEUE_FILE`, os resultados sao efemeros; com `QUEUE_FILE`, refletem o estado confirmado em disco. Nao ha indicadores de tempo medio ou SLA sem timestamps confiaveis.


## Transacoes atomicas de senhas

A rota `POST /tickets/batch` aceita **1 a 100 operacoes dependentes**, aplicadas
sob o mesmo mutex. Se qualquer operacao falhar, **nenhuma mudanca e publicada**:
nem mesmo os IDs emitidos nas etapas anteriores do lote sao consumidos.

```bash
curl -X POST http://127.0.0.1:8080/tickets/batch \
  -H 'Content-Type: application/json' \
  -d '{"actions":[{"op":"issue"},{"op":"call","desk":"A"},{"op":"resolve","id":1,"status":"completed"}]}'
```

O campo opcional `"dry_run": true` simula exatamente as mesmas transicoes sem
alterar o estado da fila. A resposta apresenta `applied`, `tickets` (estado
apos cada operacao), `next_id` e `counts`. Em caso de erro, `operacao N`
indica a primeira etapa que falhou. Conflitos de estado retornam HTTP 409;
campos/operacoes invalidos retornam HTTP 400.

| Operacao | Campos obrigatorios | Condicao |
| --- | --- | --- |
| `issue` | `op` | Emite uma nova senha |
| `call` | `desk` | Guiche livre e senha aguardando |
| `resolve` | `id`, `status` | Senha chamada; `completed` ou `absent`; `expected_desk` opcional |
| `cancel` | `id` | Senha ainda aguardando |
| `requeue` | `id` | Senha em atendimento; `expected_desk` opcional |
| `transfer` | `id`, `source`, `destination` | Guiche de origem correto e destino livre |

Na ação `requeue` em lote, `expected_desk` é comparado com o guichê ao chegar nessa etapa. Se não corresponder, a API retorna HTTP 409 e desfaz o lote inteiro, inclusive emissões anteriores na mesma requisição. A mesma verificação se aplica a `dry_run`; sem o campo, o comportamento anterior é preservado.

Campos nao utilizados sao rejeitados, assim como propriedades JSON desconhecidas,
guiches vazios, nomes de guiche acima de 64 caracteres Unicode e controles.
O corpo HTTP e limitado a 32 KiB. A autenticacao Bearer existente tambem
protege a rota, exceto em modo local sem token.

**Limites:** o lote é atômico dentro de um processo. Com `QUEUE_FILE`, o
estado final do lote é gravado antes da resposta de sucesso. Sem
`QUEUE_FILE`, a atomicidade é apenas em memória. Não há idempotência entre
requisições, trilha de eventos nem coordenação entre instâncias. A simulação
não grava e não reserva recursos: outra requisição pode mudar a fila antes
de uma confirmação posterior.

## Documentação técnica

Confira o [roteiro de validação e próximos incrementos](docs/GUIA_DE_VALIDACAO.md) para revisar a implementação e os critérios de qualidade antes de mudanças futuras.

As APIs de consulta e relatórios exigem inteiros decimais canônicos para `offset`, `limit`, `from_id` e `to_id`; notação científica, sinais `+`, zeros à esquerda e parâmetros vazios são rejeitados com erro de cliente. Os limites de paginação continuam inalterados.

## Código e roteiro de estudo

Como preservar ordem e estado se dois balcões tentarem chamar a mesma senha? O [guia de engenharia reversa](docs/ENGENHARIA_REVERSA.md) reúne o mapa dos módulos e uma pergunta técnica baseada no projeto.

Mantido por [João Junior](https://github.com/juniordev830).
