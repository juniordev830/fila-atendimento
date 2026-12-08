# Regressão: recuperação da fila pelo binário

Execute o binário real em loopback, com porta efêmera e `QUEUE_FILE` em diretório temporário. Use um guichê fictício. Emita as senhas 1 e 2 e chame a 1; somente o primeiro processo pode estar usando esse arquivo.

Pare o primeiro processo após o sucesso HTTP e reinicie com o mesmo arquivo e `QUEUE_REQUIRE_EXISTING=1`. A API deve retornar a senha 1 em atendimento no mesmo guichê e a 2 aguardando, sem guichê. Nova chamada ao guichê ocupado deve retornar HTTP 409 e não mudar o estado. Ao encerrar a 1, a nova senha deve receber ID 3, e a 2 deve continuar aguardando.

A verificação exercita recuperação depois de operações já confirmadas, não recuperação de gravações interrompidas nem acesso de dois processos ao arquivo. O teste faz parte de `go test -race ./...` e não altera o binário de produção.

O binário recebe uma porta que o sistema acabou de liberar. Em caso de colisão nesse intervalo, o teste tenta outra porta até duas vezes. A prontidão requer uma consulta HTTP autenticada com o token exclusivo do processo de teste; não depende da mensagem de inicialização.
