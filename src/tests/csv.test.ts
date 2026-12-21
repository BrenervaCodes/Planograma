import { describe, expect, it } from 'vitest'
import type { CsvOptions } from '../contracts/imports'
import { readCsv } from '../mocks/imports/csv'

const defaults: CsvOptions = { delimiter: ';', decimal: ',', encoding: 'utf-8' }
const bytes = (text: string) => new TextEncoder().encode(text).buffer

describe('parser CSV da demonstração', () => {
  it('lê BOM, CRLF, delimitadores, aspas escapadas e campos multilinha', () => {
    const csv = '\ufeffSKU;Nome;Marca\r\n\r\n00015;"A;B\r\n""Especial""";Loja\r\n00016;B;\r\n'
    const result = readCsv(bytes(csv), defaults)
    expect(result.columns).toEqual(['SKU', 'Nome', 'Marca'])
    expect(result.rows).toEqual([
      { line: 3, cells: ['00015', 'A;B\n"Especial"', 'Loja'] },
      { line: 5, cells: ['00016', 'B', ''] },
    ])
  })

  it('lê CSV delimitado por vírgula em Windows-1252', () => {
    const csv = Uint8Array.from(
      [...'SKU,Nome\n01,Caf'].map((char) => char.charCodeAt(0)).concat(233),
    ).buffer
    const result = readCsv(csv, { ...defaults, delimiter: ',', encoding: 'windows-1252' })
    expect(result.rows[0].cells).toEqual(['01', 'Café'])
    expect(() => readCsv(csv, { ...defaults, delimiter: ',' })).toThrow('codificação')
  })

  it('indica erro estrutural e arquivos sem linhas para importar', () => {
    expect(() => readCsv(bytes('SKU;Nome\n00015;"Descrição'), defaults)).toThrow('linha 2')
    expect(() => readCsv(bytes('SKU,Nome\n01,Descrição'), defaults)).toThrow('delimitador')
    expect(() => readCsv(bytes('SKU;Nome\n'), defaults)).toThrow('ao menos uma linha')
  })
})
