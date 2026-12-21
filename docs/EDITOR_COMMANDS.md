# Comandos do editor propostos

Cada operação de usuário deve ser uma transação que aplica mudanças de domínio e registra dados para desfazer. Arrastes geram um único comando ao terminar. Operações em seleção múltipla são atômicas para desfazer e refazer.

| Comando                                 | Efeito                                                           |
| --------------------------------------- | ---------------------------------------------------------------- |
| `add`, `move`, `remove`                 | cria, reposiciona ou remove exposições e elementos               |
| `setFacings`, `setDepth`, `setStacking` | altera a configuração de uma exposição                           |
| `align`, `distribute`, `group`          | organiza vários elementos de uma seleção                         |
| `duplicate`, `paste`                    | cria novos IDs e realoca os elementos nas coordenadas escolhidas |
| `editFixture`, `editShelf`              | altera as geometrias e revalida exposições afetadas              |

Separe seleção, zoom e pan do histórico persistido. Proponha cap por operações e memória após benchmark. Defina foco, atalhos, operação equivalente por teclado e mensagens sobre conflitos de posição para cada ferramenta.
