# Motor de planogramas

## Primeira versão em uso

O motor TypeScript usa a geometria do documento e posições em milímetros. As comparações usam centésimos inteiros de milímetro. A camada visual usa HTML e CSS com escala, zoom e rolagem contida na área de trabalho. As gôndolas têm alças para reordenar e as exposições podem ser arrastadas entre prateleiras. As setas movem exposições na horizontal e prateleiras na vertical. Ajuste por coordenada, orientação, cópia, exclusão e desfazer e refazer também ficam disponíveis no editor.

O motor verifica ocupação horizontal, profundidade, altura livre até a prateleira superior e colisão entre exposições. Ele retorna a primeira inconsistência de uma operação na interface e no mock. A capacidade disponível é calculada pelas dimensões e pelas quantidades distribuídas em frentes, fileiras e pilhas. A carga em quilogramas da prateleira é informativa. Sua validação depende do peso de embalagem no catálogo. A camada visual exibe as fotos vinculadas no catálogo e usa o SKU quando a imagem estiver indisponível.

O histórico local cobre até 60 comandos. O servidor recebe a lista completa e valida o rascunho a cada gravação. As alterações locais ficam em memória e passam a integrar o rascunho após confirmação do mock.

## Evolução da renderização

React Konva permanece como opção para a evolução que exigir desenho em Canvas, seleção múltipla e exportação PNG. O motor e o documento já são independentes da renderização. [Camadas e desempenho do Konva](https://konvajs.org/docs/performance/All_Performance_Tips.html) e [exportação de imagens](https://konvajs.org/docs/data_and_serialization/High-Quality-Export.html).

Fabric.js oferece um modelo interativo de objetos com seleção e exportação SVG integradas. A integração exigiria sincronização entre o estado imperativo do Canvas e o documento React. Manter o documento de negócio independente facilita persistência e validação. [Documentação dos conceitos centrais do Fabric.js](https://www.fabricjs.com/docs/core-concepts/).

A capacidade com milhares de elementos depende de um benchmark no editor implementado. Compare pan, zoom, arraste, seleção múltipla, consumo de memória e exportação com catálogos e documentos em faixas de volume distintas.
