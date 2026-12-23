import { ElMessageBox } from 'element-plus'

let loadingNotice = false
export function pageLoadError(error: unknown) {
  if (loadingNotice) return
  loadingNotice = true
  const chunk =
    /dynamically imported module|Loading chunk|Importing a module script/i.test(
      String(error),
    )
  void ElMessageBox.confirm(
    chunk
      ? '页面资源加载失败，可能有新版本发布。请检查网络后重新加载。'
      : '页面暂时无法打开，请重试。',
    '页面加载失败',
    {
      confirmButtonText: '重新加载',
      cancelButtonText: '取消',
      type: 'warning',
    },
  )
    .then(() => window.location.reload())
    .catch(() => {})
    .finally(() => {
      loadingNotice = false
    })
}
