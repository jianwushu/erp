import { calcDocPricing, roundPrice, toDecimal, type DecimalInput } from '../utils/pricing'

export interface PriceFieldMapping {
  qtyKey?: string
  priceKey?: string
  priceWithTaxKey?: string
  taxRateKey?: string
  discountKey?: string
}

const DEFAULT_MAPPING: Required<PriceFieldMapping> = {
  qtyKey: 'qty',
  priceKey: 'price',
  priceWithTaxKey: 'priceWithTax',
  taxRateKey: 'taxRate',
  discountKey: 'discountRate',
}

/**
 * 仅做单价口径换算（用于无数量或数量为 0 的价目表/调价单/底价等场景）。
 */
export function calcUnitPricePair(
  price: DecimalInput,
  priceWithTax: DecimalInput,
  taxRate: DecimalInput,
  taxIncluded: boolean,
): { price: string; priceWithTax: string } {
  const rate = toDecimal(taxRate)
  const factor = toDecimal(1).add(rate.div(toDecimal(100)))
  if (taxIncluded) {
    const pwt = roundPrice(toDecimal(priceWithTax))
    const p = factor.isZero() ? pwt : roundPrice(pwt.div(factor))
    return { price: p.toString(), priceWithTax: pwt.toString() }
  }
  const p = roundPrice(toDecimal(price))
  const pwt = roundPrice(p.mul(factor))
  return { price: p.toString(), priceWithTax: pwt.toString() }
}

/**
 * 在切换含税/未税录入口径前，按切换前的口径把实时反算出的双侧单价写回各行，
 * 避免切换口径瞬间另一侧单价为 0 或旧值导致金额跳变。
 */
export function syncPricesOnTaxModeChange<T extends Record<string, any>>(
  rows: T[],
  prevTaxIncluded: boolean,
  mapping?: PriceFieldMapping,
  exchangeRate: DecimalInput = 1,
): void {
  if (!Array.isArray(rows) || rows.length === 0) return
  const m = { ...DEFAULT_MAPPING, ...mapping }

  const priced = calcDocPricing({
    taxIncluded: prevTaxIncluded,
    exchangeRate,
    lines: rows.map((r) => {
      const rawQty = r[m.qtyKey]
      const qtyDec = toDecimal(rawQty)
      return {
        qty: qtyDec.isZero() ? 1 : rawQty,
        price: r[m.priceKey] ?? 0,
        priceWithTax: r[m.priceWithTaxKey] ?? 0,
        taxRate: r[m.taxRateKey] ?? 0,
        discountRate: r[m.discountKey] ?? 0,
      }
    }),
  })

  rows.forEach((row, idx) => {
    const line = priced.lines[idx]
    if (!line) return
    const target = row as Record<string, any>
    target[m.priceKey] = line.price
    target[m.priceWithTaxKey] = line.priceWithTax
  })
}
