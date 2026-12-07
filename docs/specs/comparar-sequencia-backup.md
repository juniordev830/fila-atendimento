# Conferir a sequência antes de recuperar a fila

Um backup íntegro pode ser mais antigo que o snapshot atual. Restaurá-lo
sem conferir a sequência pode voltar a emitir números já utilizados.

## Critérios de aceitação

- `--check-snapshot BACKUP --against-current ATUAL` valida ambos os
  snapshots com o leitor existente, sem alterar arquivos nem abrir HTTP.
- Rejeita com código 1 se o próximo ID do backup estiver abaixo do próximo
  ID atual, ou se algum snapshot estiver inválido ou inacessível.
- Aceita sequência igual ou maior sem imprimir IDs, caminhos ou conteúdo.
  Argumentos ausentes/extras devolvem código 2; a forma original continua igual.
- Compare snapshots da mesma fila com o servidor parado. O resultado não
  prova que os estados são iguais ou que existe um backup recuperável em disco.
  Se o atual estiver perdido, não é possível confirmar a sequência por este comando.
