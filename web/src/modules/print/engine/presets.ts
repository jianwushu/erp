import type { PrintBizMeta, TemplateType } from '@/modules/print/api'

const MM_TO_PT = 2.8346

/**
 * 根据业务元数据与模板类型生成开箱可用的 hiprint 初始画布 JSON，
 * 支持：普通单据（doc）、套打模板（overlay）、热敏标签（label，含条码与二维码）。
 */
export function buildPresetSchema(
  biz: PrintBizMeta | null | undefined,
  templateType: TemplateType,
  widthMm: number,
  heightMm: number,
): Record<string, any> {
  const wPt = Math.round(widthMm * MM_TO_PT)
  const hPt = Math.round(heightMm * MM_TO_PT)
  const elements: any[] = []

  if (templateType === 'label') {
    const titleField = biz?.headerFields.find((f) => f.key.includes('Name') || f.key.includes('name'))
    const codeField = biz?.headerFields.find((f) => f.type === 'barcode') || biz?.headerFields[0]
    const qrField = biz?.headerFields.find((f) => f.type === 'qrcode')
    const specField = biz?.headerFields.find((f) => f.key === 'spec' || f.key === 'zone')

    if (titleField) {
      elements.push({
        options: {
          left: 8,
          top: 6,
          height: 18,
          width: Math.max(80, wPt - 64),
          field: titleField.key,
          title: titleField.label,
          testData: titleField.example || titleField.label,
          fontSize: 10,
          fontWeight: '700',
          hideTitle: true,
        },
        printElementType: { title: titleField.label, type: 'text' },
      })
    }
    if (specField) {
      elements.push({
        options: {
          left: 8,
          top: 25,
          height: 14,
          width: Math.max(80, wPt - 64),
          field: specField.key,
          title: specField.label,
          testData: specField.example || '',
          fontSize: 8.5,
        },
        printElementType: { title: specField.label, type: 'text' },
      })
    }
    if (codeField) {
      elements.push({
        options: {
          left: 8,
          top: Math.max(42, hPt - 54),
          height: 36,
          width: Math.max(90, wPt - 66),
          field: codeField.key,
          title: codeField.label,
          testData: codeField.example || 'CODE128',
          textType: 'barcode',
          barcodeMode: 'CODE128',
          hideTitle: true,
        },
        printElementType: { title: '条形码', type: 'text' },
      })
    }
    if (qrField) {
      const qrSize = Math.min(48, Math.max(36, Math.round(hPt * 0.48)))
      elements.push({
        options: {
          left: Math.max(10, wPt - qrSize - 8),
          top: 8,
          height: qrSize,
          width: qrSize,
          field: qrField.key,
          title: qrField.label,
          testData: qrField.example || 'QR',
          textType: 'qrcode',
          hideTitle: true,
        },
        printElementType: { title: '二维码', type: 'text' },
      })
    }
  } else if (templateType === 'overlay') {
    // 套打模式：只生成无标题的动态定位文本块，方便用户拖拽对齐扫描底图空格
    const fields = (biz?.headerFields || []).slice(0, 6)
    fields.forEach((f, idx) => {
      const col = idx % 2
      const row = Math.floor(idx / 2)
      elements.push({
        options: {
          left: 24 + col * Math.round((wPt - 60) / 2),
          top: 24 + row * 24,
          height: 18,
          width: 150,
          field: f.key,
          title: f.label,
          testData: f.example || f.label,
          fontSize: 9.5,
          hideTitle: true,
        },
        printElementType: { title: f.label, type: 'text' },
      })
    })
  } else {
    // 普通单据（doc）：标题 + 单号条码 + 双列单头 + 动态明细表 + 合计与页尾签字栏
    const docTitle = biz?.name || '业务单据'
    elements.push({
      options: {
        left: 20,
        top: 14,
        height: 28,
        width: wPt - 40,
        title: docTitle,
        fontSize: 16,
        fontWeight: '700',
        textAlign: 'center',
        lineHeight: 26,
      },
      printElementType: { title: '单据标题', type: 'text' },
    })

    const barcodeField = biz?.headerFields.find((f) => f.type === 'barcode')
    if (barcodeField) {
      elements.push({
        options: {
          left: wPt - 160,
          top: 10,
          height: 34,
          width: 140,
          field: barcodeField.key,
          title: barcodeField.label,
          testData: barcodeField.example || 'BILL001',
          textType: 'barcode',
          barcodeMode: 'CODE128',
          hideTitle: true,
        },
        printElementType: { title: '单号条码', type: 'text' },
      })
    }

    const headerFields = (biz?.headerFields || []).filter(
      (f) => f.type !== 'qrcode' && !f.key.includes('Amount') && !f.key.includes('Qty'),
    ).slice(0, 6)
    headerFields.forEach((f, idx) => {
      const col = idx % 3
      const row = Math.floor(idx / 3)
      const colW = Math.floor((wPt - 40) / 3)
      elements.push({
        options: {
          left: 20 + col * colW,
          top: 52 + row * 20,
          height: 18,
          width: colW - 8,
          field: f.key,
          title: f.label,
          testData: f.example || '',
          fontSize: 9,
        },
        printElementType: { title: f.label, type: 'text' },
      })
    })

    const table = biz?.tables?.[0]
    if (table && table.columns.length > 0) {
      const cols = table.columns.slice(0, 9).map((c) => ({
        title: c.label,
        field: c.key,
        width: Math.floor((wPt - 44) / Math.min(9, table.columns.length)),
        align: c.type === 'number' || c.type === 'money' ? 'right' : 'left',
        checked: true,
      }))
      elements.push({
        options: {
          left: 20,
          top: 98,
          height: 90,
          width: wPt - 40,
          field: table.key,
          tableHeaderRepeat: 'page',
          tableBorder: 'border',
          tableHeaderCellBorder: 'border',
          tableBodyCellBorder: 'border',
          columns: [cols],
        },
        printElementType: { title: table.label, type: 'table' },
      })
    }

    const amountField = biz?.headerFields.find((f) => f.key === 'totalAmountWithTax')
    const upperField = biz?.headerFields.find((f) => f.key === 'totalAmountUpper')
    if (upperField) {
      elements.push({
        options: {
          left: 20,
          top: 210,
          height: 18,
          width: Math.round((wPt - 40) * 0.65),
          field: upperField.key,
          title: upperField.label,
          testData: upperField.example || '',
          fontSize: 9.5,
          fontWeight: '600',
        },
        printElementType: { title: upperField.label, type: 'text' },
      })
    }
    if (amountField) {
      elements.push({
        options: {
          left: Math.round(wPt * 0.68),
          top: 210,
          height: 18,
          width: Math.round((wPt - 40) * 0.3),
          field: amountField.key,
          title: amountField.label,
          testData: amountField.example || '',
          fontSize: 9.5,
          fontWeight: '700',
          textAlign: 'right',
        },
        printElementType: { title: amountField.label, type: 'text' },
      })
    }

    // 底部签字栏与系统打印信息
    elements.push({
      options: {
        left: 20,
        top: 242,
        height: 18,
        width: 160,
        field: 'createdByName',
        title: '制单人',
        testData: '管理员',
        fontSize: 9,
      },
      printElementType: { title: '制单人', type: 'text' },
    })
    elements.push({
      options: {
        left: 200,
        top: 242,
        height: 18,
        width: 160,
        title: '审核/签收：______________',
        fontSize: 9,
      },
      printElementType: { title: '签收栏', type: 'text' },
    })
    elements.push({
      options: {
        left: wPt - 200,
        top: 242,
        height: 18,
        width: 180,
        field: '_printTime',
        title: '打印时间',
        testData: '2026-12-30 10:00:00',
        fontSize: 8.5,
        textAlign: 'right',
      },
      printElementType: { title: '打印时间', type: 'text' },
    })
  }

  return {
    panels: [
      {
        index: 0,
        name: 1,
        height: heightMm,
        width: widthMm,
        paperHeader: 0,
        paperFooter: hPt,
        printElements: elements,
        paperNumberLeft: Math.max(10, wPt - 46),
        paperNumberTop: Math.max(10, hPt - 18),
        paperNumberDisabled: templateType === 'label' || templateType === 'overlay',
        paperNumberContinue: true,
        watermarkOptions: { content: '' },
      },
    ],
  }
}

/**
 * 构建十字校准测试页模板（用于套打 / 热敏打印机物理毫米偏移测量）。
 */
export function buildCalibrationSchema(widthMm: number, heightMm: number): Record<string, any> {
  const wPt = Math.round(widthMm * MM_TO_PT)
  const hPt = Math.round(heightMm * MM_TO_PT)
  const cx = Math.round(wPt / 2)
  const cy = Math.round(hPt / 2)

  return {
    panels: [
      {
        index: 0,
        name: 1,
        width: widthMm,
        height: heightMm,
        paperHeader: 0,
        paperFooter: hPt,
        paperNumberDisabled: true,
        printElements: [
          {
            options: { left: 14, top: cy, width: Math.max(40, wPt - 28), height: 9, borderWidth: '0.75' },
            printElementType: { title: '水平校准线', type: 'hline' },
          },
          {
            options: { left: cx, top: 14, width: 9, height: Math.max(40, hPt - 28), borderWidth: '0.75' },
            printElementType: { title: '垂直校准线', type: 'vline' },
          },
          {
            options: {
              left: 16,
              top: 16,
              width: Math.min(260, wPt - 32),
              height: 36,
              title: `套打/标签物理偏移校准测试页 (${widthMm}×${heightMm}mm)\n请测量中心十字线偏差，调整 X/Y 偏移量(mm)`,
              fontSize: 8.5,
            },
            printElementType: { title: '校准说明', type: 'text' },
          },
        ],
      },
    ],
  }
}
