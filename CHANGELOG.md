# Histórico

## 0.1.0 — candidato para avaliação local

- Empacotamento executável reprodutível Linux amd64, manifesto SHA-256 e avisos do Go.
- Instruções de instalação, backup e retorno de versão.
- Valida a credencial antes de preparar o snapshot de escrita e recusa caminhos finais não regulares.
- Recusa escritas de navegador de outra origem antes de alterar a fila; no modo sem token, recusa Host não loopback.
- Exporta resumo CSV agregado por status sem identificadores de senhas e guichês.
- Preserva os fluxos da API e o formato de snapshot existentes.
