import Decimal from 'decimal.js'

// 配置高精度与 ROUND_HALF_UP，与后端 shopspring/decimal 行为完全一致
const ErpDecimal = Decimal.clone({
  precision: 34,
  rounding: Decimal.ROUND_HALF_UP,
})

const ZERO = new ErpDecimal(0)
const ONE = new ErpDecimal(1)
const HUNDRED = new ErpDecimal(100)

export type DecimalInput = string | number | Decimal | null | undefined

export function toDecimal(v: DecimalInput): Decimal {
  if (v === null || v === undefined || v === '') return ZERO
  return new ErpDecimal(v)
}

export function roundAmount(d: Decimal): Decimal {
  return d.toDecimalPlaces(2, Decimal.ROUND_HALF_UP)
}

export function roundPrice(d: Decimal): Decimal {
  return d.toDecimalPlaces(6, Decimal.ROUND_HALF_UP)
}

export interface PricingLineInput {
  qty: DecimalInput
  price?: DecimalInput
  priceWithTax?: DecimalInput
  taxRate?: DecimalInput
  discountRate?: DecimalInput
}

export interface PricingLineResult {
  qty: string
  price: string
  priceWithTax: string
  taxRate: string
  discountRate: string
  amount: string
  taxAmount: string
  amountWithTax: string
  amountLocal: string
  taxAmountLocal: string
  amountWithTaxLocal: string
}

export interface PricingDocInput {
  taxIncluded: boolean
  exchangeRate?: DecimalInput
  targetAmountWithTax?: DecimalInput
  lines: PricingLineInput[]
}

export interface PricingDocResult {
  lines: PricingLineResult[]
  amount: string
  taxAmount: string
  amountWithTax: string
  amountLocal: string
  taxAmountLocal: string
  amountWithTaxLocal: string
}

interface InternalLine {
  qty: Decimal
  price: Decimal
  priceWithTax: Decimal
  taxRate: Decimal
  discountRate: Decimal
  amount: Decimal
  taxAmount: Decimal
  amountWithTax: Decimal
  amountLocal: Decimal
  taxAmountLocal: Decimal
  amountWithTaxLocal: Decimal
}

function withLocal(l: Omit<InternalLine, 'amountLocal' | 'taxAmountLocal' | 'amountWithTaxLocal'>, fx: Decimal): InternalLine {
  const amountWithTaxLocal = roundAmount(l.amountWithTax.mul(fx))
  const amountLocal = roundAmount(l.amount.mul(fx))
  const taxAmountLocal = amountWithTaxLocal.sub(amountLocal)
  return { ...l, amountLocal, taxAmountLocal, amountWithTaxLocal }
}

function calcLineInternal(input: PricingLineInput, taxIncluded: boolean, fx: Decimal): InternalLine {
  const qty = toDecimal(input.qty)
  const taxRate = toDecimal(input.taxRate)
  const discountRate = toDecimal(input.discountRate)

  const discountFactor = ONE.sub(discountRate.div(HUNDRED))
  const taxFactor = ONE.add(taxRate.div(HUNDRED))

  let amount = ZERO
  let taxAmount = ZERO
  let amountWithTax = ZERO
  let price = ZERO
  let priceWithTax = ZERO

  if (taxIncluded) {
    const inPwt = toDecimal(input.priceWithTax)
    priceWithTax = roundPrice(inPwt)
    amountWithTax = roundAmount(qty.mul(inPwt).mul(discountFactor))
    amount = roundAmount(amountWithTax.div(taxFactor))
    taxAmount = amountWithTax.sub(amount)
    if (!qty.isZero()) {
      price = roundPrice(amount.div(qty))
    }
  } else {
    const inPrice = toDecimal(input.price)
    price = roundPrice(inPrice)
    amount = roundAmount(qty.mul(inPrice).mul(discountFactor))
    taxAmount = roundAmount(amount.mul(taxRate).div(HUNDRED))
    amountWithTax = amount.add(taxAmount)
    if (!qty.isZero()) {
      priceWithTax = roundPrice(amountWithTax.div(qty))
    }
  }

  return withLocal({ qty, price, priceWithTax, taxRate, discountRate, amount, taxAmount, amountWithTax }, fx)
}

/** 整单价税计算（与后端 server/pkg/erpkit/pricing.CalcDoc 逐行对齐，前端即时显示用，落库以后端为准） */
export function calcDocPricing(input: PricingDocInput): PricingDocResult {
  let fx = toDecimal(input.exchangeRate)
  if (fx.isZero()) fx = ONE

  const lines: InternalLine[] = []
  let sumWithTax = ZERO
  for (const li of input.lines) {
    const r = calcLineInternal(li, input.taxIncluded, fx)
    lines.push(r)
    sumWithTax = sumWithTax.add(r.amountWithTax)
  }

  if (input.targetAmountWithTax !== undefined && input.targetAmountWithTax !== null && input.targetAmountWithTax !== '' && lines.length > 0 && !sumWithTax.isZero()) {
    const target = roundAmount(toDecimal(input.targetAmountWithTax))
    let allocated = ZERO
    let lastNonZero = lines.length - 1
    for (let i = lines.length - 1; i >= 0; i--) {
      if (!lines[i].amountWithTax.isZero()) {
        lastNonZero = i
        break
      }
    }
    for (let i = 0; i < lines.length; i++) {
      let lineTarget: Decimal
      if (i === lastNonZero) {
        lineTarget = target.sub(allocated)
      } else {
        lineTarget = roundAmount(target.mul(lines[i].amountWithTax).div(sumWithTax))
        allocated = allocated.add(lineTarget)
      }
      const taxFactor = ONE.add(lines[i].taxRate.div(HUNDRED))
      const amt = roundAmount(lineTarget.div(taxFactor))
      const tax = lineTarget.sub(amt)
      let p = ZERO
      let pwt = ZERO
      if (!lines[i].qty.isZero()) {
        p = roundPrice(amt.div(lines[i].qty))
        pwt = roundPrice(lineTarget.div(lines[i].qty))
      }
      lines[i] = withLocal(
        {
          qty: lines[i].qty,
          price: p,
          priceWithTax: pwt,
          taxRate: lines[i].taxRate,
          discountRate: lines[i].discountRate,
          amount: amt,
          taxAmount: tax,
          amountWithTax: lineTarget,
        },
        fx,
      )
    }
  }

  let amount = ZERO
  let taxAmount = ZERO
  let amountWithTax = ZERO
  let amountLocal = ZERO
  let taxAmountLocal = ZERO
  let amountWithTaxLocal = ZERO

  const outLines: PricingLineResult[] = lines.map((r) => {
    amount = amount.add(r.amount)
    taxAmount = taxAmount.add(r.taxAmount)
    amountWithTax = amountWithTax.add(r.amountWithTax)
    amountLocal = amountLocal.add(r.amountLocal)
    taxAmountLocal = taxAmountLocal.add(r.taxAmountLocal)
    amountWithTaxLocal = amountWithTaxLocal.add(r.amountWithTaxLocal)
    return {
      qty: r.qty.toString(),
      price: r.price.toString(),
      priceWithTax: r.priceWithTax.toString(),
      taxRate: r.taxRate.toString(),
      discountRate: r.discountRate.toString(),
      amount: r.amount.toString(),
      taxAmount: r.taxAmount.toString(),
      amountWithTax: r.amountWithTax.toString(),
      amountLocal: r.amountLocal.toString(),
      taxAmountLocal: r.taxAmountLocal.toString(),
      amountWithTaxLocal: r.amountWithTaxLocal.toString(),
    }
  })

  return {
    lines: outLines,
    amount: amount.toString(),
    taxAmount: taxAmount.toString(),
    amountWithTax: amountWithTax.toString(),
    amountLocal: amountLocal.toString(),
    taxAmountLocal: taxAmountLocal.toString(),
    amountWithTaxLocal: amountWithTaxLocal.toString(),
  }
}
