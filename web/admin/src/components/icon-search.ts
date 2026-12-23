// Chinese keywords are optional search hints. The installed library determines
// the actual choices, including icons added in later releases.
const hints: Record<string, string> = {
  Menu: '菜单 导航',
  Grid: '网格 应用',
  Document: '文档 日志',
  Files: '文件 文档',
  Folder: '文件夹 目录',
  Collection: '字典 收藏',
  List: '列表 清单',
  Tickets: '票据 订单',
  Setting: '设置 配置 系统',
  SetUp: '设置 配置',
  Operation: '操作 设置',
  Tools: '工具 开发',
  Management: '管理',
  Monitor: '显示器 服务 监控',
  Platform: '平台 服务',
  Cpu: '芯片 系统',
  Connection: '连接 网络',
  House: '首页 主页 房子',
  Home: '首页 主页 房子',
  User: '用户 会员 管理员 账号 人员',
  Avatar: '头像 用户 个人',
  Lock: '锁 安全 权限',
  Key: '钥匙 权限 角色',
  View: '查看 眼睛 预览',
  Hide: '隐藏 眼睛',
  Alarm: '闹钟 定时',
  Calendar: '日历 日期 定时',
  Clock: '时间 时钟',
  Timer: '时间 定时 任务',
  Data: '数据 图表 统计',
  DataBoard: '工作台 看板 概览',
  Chart: '图表 统计 趋势',
  Histogram: '柱状图 统计',
  Money: '金额 金钱 财务',
  Wallet: '钱包 余额 财务',
  Coin: '金币 货币 积分',
  CreditCard: '银行卡 支付',
  Shop: '商店 商城 购物 店铺',
  Goods: '商品 货物',
  Box: '盒子 包裹',
  Sell: '销售 卖',
  Present: '礼物 奖励',
  Message: '消息 邮件',
  Bell: '铃铛 通知 消息',
  Notification: '通知',
  Chat: '聊天 消息',
  Phone: '电话 手机',
  Location: '位置 定位 地址',
  Map: '地图',
  Picture: '图片 相册',
  Camera: '相机 拍照',
  Video: '视频',
  Star: '星星 收藏',
  Edit: '编辑 修改',
  Delete: '删除 垃圾桶',
  Upload: '上传 导入',
  Download: '下载 导出',
  Plus: '新增 添加',
  Search: '搜索 查询',
  Arrow: '箭头 方向',
  Refresh: '刷新 重试',
  Check: '勾 选择 确认',
  Warning: '警告 提示',
  Info: '信息 关于',
  Link: '链接',
}

const keywords = Object.entries(hints)

export function filterIcons(names: string[], query: string) {
  const text = query
    .trim()
    .toLowerCase()
    .replace(/[\s_-]/g, '')
  if (!text) return names
  return names.filter(
    (name) =>
      name.toLowerCase().includes(text) ||
      keywords.some(
        ([part, label]) => name.includes(part) && label.includes(text),
      ),
  )
}
