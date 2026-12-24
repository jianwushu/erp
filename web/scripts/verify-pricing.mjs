import { readFileSync } from 'node:fs'
import { resolve, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import Decimal from 'decimal.js'
import { calcDocPricing } from '../src/erp-kit/utils/pricing.ts'

const __dirname = dirname(fileURLToPath(import.meta.url))
const vectorsPath = resolve(__dirname, '../../server/pkg/erpkit/pricing/testdata/vectors.json')
const vectors = JSON.parse(readFileSync(vectorsPath, 'utf8'))

const assertEq = (label, want, got) => {
  if (!new Decimal(want).equals(new Decimal(got))) {
    throw new Error(`${label}: want ${want}, got ${got}`)
  }
}

for (const tc of vectors) {
  const got = calcDocPricing(tc.input)
  assertEq(`${tc.name}.amount`, tc.expected.amount, got.amount)
  assertEq(`${tc.name}.taxAmount`, tc.expected.taxAmount, got.taxAmount)
  assertEq(`${tc.name}.amountWithTax`, tc.expected.amountWithTax, got.amountWithTax)
  assertEq(`${tc.name}.amountLocal`, tc.expected.amountLocal, got.amountLocal)
  assertEq(`${tc.name}.taxAmountLocal`, tc.expected.taxAmountLocal, got.taxAmountLocal)
  assertEq(`${tc.name}.amountWithTaxLocal`, tc.expected.amountWithTaxLocal, got.amountWithTaxLocal)
  if (got.lines.length !== tc.expected.lines.length) {
    throw new Error(`${tc.name}.lines.length mismatch`)
  }
  tc.expected.lines.forEach((wl, i) => {
    const gl = got.lines[i]
    assertEq(`${tc.name}.lines[${i}].price`, wl.price, gl.price)
    assertEq(`${tc.name}.lines[${i}].priceWithTax`, wl.priceWithTax, gl.priceWithTax)
    assertEq(`${tc.name}.lines[${i}].amount`, wl.amount, gl.amount)
    assertEq(`${tc.name}.lines[${i}].taxAmount`, wl.taxAmount, gl.taxAmount)
    assertEq(`${tc.name}.lines[${i}].amountWithTax`, wl.amountWithTax, gl.amountWithTax)
  })
  console.log(`PASS ${tc.name}`)
}
console.log(`ALL ${vectors.length} SHARED PRICING VECTORS MATCH BACKEND!`)
