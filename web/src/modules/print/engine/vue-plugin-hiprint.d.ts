declare module 'vue-plugin-hiprint' {
  export const hiprint: any
  export class defaultElementTypeProvider {
    constructor(options?: any)
  }
  export function autoConnect(callback?: (status: boolean, msg: string) => void): void
  export function disAutoConnect(): void
}

declare module 'vue-plugin-hiprint/dist/print-lock.css'
