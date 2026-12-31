import { createVNode, defineComponent, h, reactive, render, type AppContext } from 'vue'
import PrintDialog from '@/modules/print/components/PrintDialog.vue'

export interface OpenPrintDialogOptions {
  bizType: string
  ids: string[]
  title?: string
  params?: Record<string, any>
  editableLineRemark?: boolean
}

const dialogState = reactive({
  visible: false,
  bizType: '',
  ids: [] as string[],
  title: '打印预览',
  params: undefined as Record<string, any> | undefined,
  editableLineRemark: false,
})

let mounted = false
let hostEl: HTMLElement | null = null

const GlobalPrintDialogHost = defineComponent({
  name: 'GlobalPrintDialogHost',
  setup() {
    return () =>
      h(PrintDialog, {
        modelValue: dialogState.visible,
        'onUpdate:modelValue': (v: boolean) => {
          dialogState.visible = v
        },
        bizType: dialogState.bizType,
        ids: dialogState.ids,
        title: dialogState.title,
        params: dialogState.params,
        editableLineRemark: dialogState.editableLineRemark,
      })
  },
})

function ensureMounted(appContext?: AppContext | null) {
  if (mounted) return
  hostEl = document.createElement('div')
  hostEl.setAttribute('data-print-dialog-host', 'true')
  document.body.appendChild(hostEl)
  const vnode = createVNode(GlobalPrintDialogHost)
  if (appContext) {
    vnode.appContext = appContext
  }
  render(vnode, hostEl)
  mounted = true
}

/**
 * 打开全局单例打印预览弹窗（由 TableRowActions 或任意业务入口调用，避免在列表每行重复挂载弹窗）。
 */
export function openPrintDialog(opts: OpenPrintDialogOptions, appContext?: AppContext | null): void {
  if (!opts.bizType || !opts.ids?.length) return
  ensureMounted(appContext)
  dialogState.bizType = opts.bizType
  dialogState.ids = [...opts.ids]
  dialogState.title = opts.title || '打印预览'
  dialogState.params = opts.params ? { ...opts.params } : undefined
  dialogState.editableLineRemark = Boolean(opts.editableLineRemark)
  dialogState.visible = true
}
