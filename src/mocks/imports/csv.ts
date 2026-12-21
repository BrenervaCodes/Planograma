import type { CsvOptions, CsvSample } from '../../contracts/imports'

export class CsvFormatError extends Error {}

export function readCsv(bytes: ArrayBuffer, { delimiter, encoding }: CsvOptions) {
  let text: string
  try {
    text = new TextDecoder(encoding, { fatal: true }).decode(bytes)
  } catch {
    throw new CsvFormatError('Não foi possível ler o arquivo com a codificação selecionada.')
  }

  const records: CsvSample[] = []
  let line = 1
  let start = 1
  let state: 'plain' | 'quoted' | 'closed' = 'plain'
  let cells: string[] = []
  let value = ''

  function addCell() {
    cells.push(value)
    value = ''
    state = 'plain'
  }

  function addRecord() {
    addCell()
    if (cells.length > 1 || cells[0].trim()) records.push({ line: start, cells })
    cells = []
    start = line + 1
  }

  for (let index = 0; index < text.length; index++) {
    const char = text[index]
    const newline = char === '\r' || char === '\n'
    if (char === '\r' && text[index + 1] === '\n') index++

    if (state === 'quoted') {
      if (char === '"') {
        if (text[index + 1] === '"') {
          value += '"'
          index++
        } else state = 'closed'
      } else value += newline ? '\n' : char
    } else if (newline) addRecord()
    else if (char === delimiter) addCell()
    else if (state === 'closed') {
      if (char !== ' ' && char !== '\t')
        throw new CsvFormatError(`Caractere após o fechamento das aspas na linha ${line}.`)
    } else if (char === '"') {
      if (value) throw new CsvFormatError(`Aspas inesperadas na linha ${line}.`)
      state = 'quoted'
    } else value += char

    if (newline) line++
  }

  if (state === 'quoted')
    throw new CsvFormatError(`Campo entre aspas sem fechamento na linha ${start}.`)
  addRecord()

  const [header, ...rows] = records
  if (!header || header.cells.length < 2 || header.cells.every((cell) => !cell.trim())) {
    throw new CsvFormatError(
      'O cabeçalho precisa ter colunas separadas pelo delimitador escolhido.',
    )
  }
  if (!rows.length)
    throw new CsvFormatError(
      'O CSV precisa conter ao menos uma linha de produto além do cabeçalho.',
    )

  return { columns: header.cells.map((cell) => cell.trim()), rows }
}
