# Devolver uma senha com o guichê esperado

- Em `POST /requeue`, informe o guichê exibido quando a operação foi iniciada em `expected_desk`. A API usa a mesma normalização de nomes que `/resolve`.
- Se uma senha em atendimento mudou para outro guichê, o pedido retorna HTTP 409 sem liberar o guichê atual nem alterar a fila ou o snapshot. Um nome inválido retorna HTTP 400.
- Com o guichê correto, a senha volta à posição determinada pela ordem de emissão. Sem guichê esperado, o pedido conserva o comportamento anterior.
- A ação `requeue` de `POST /tickets/batch` também aceita `expected_desk`. O guichê é verificado no estado já preparado pelas etapas anteriores; se não corresponder, a transação inteira é rejeitada e nenhum ID é consumido. A simulação aplica a mesma regra.
- O teste pelo binário real confirma a recusa antes e o guichê ativo depois de reiniciar com o mesmo snapshot.
