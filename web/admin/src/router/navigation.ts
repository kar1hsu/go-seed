import { defineAsyncComponent, type Component } from 'vue'
import {
  Menu,
  DataBoard,
  Monitor,
  Document,
  InfoFilled,
  Lock,
  User,
  Key,
  Collection,
  Setting,
  FolderOpened,
  Timer,
  Calendar,
  Tools,
  Files,
  Folder,
  House,
  OfficeBuilding,
  Tickets,
  List,
  Edit,
  Picture,
  Bell,
  Coin,
  DataAnalysis,
  Shop,
  Grid,
  Management,
  Operation,
  Box,
} from '@element-plus/icons-vue'

// The built-in navigation needs only this small part of the library on login.
const builtins: Record<string, Component> = {
  Menu,
  DataBoard,
  Monitor,
  Document,
  InfoFilled,
  Lock,
  User,
  Key,
  Collection,
  Setting,
  FolderOpened,
  Timer,
  Calendar,
  Tools,
  Files,
  Folder,
  House,
  OfficeBuilding,
  Tickets,
  List,
  Edit,
  Picture,
  Bell,
  Coin,
  DataAnalysis,
  Shop,
  Grid,
  Management,
  Operation,
  Box,
}

export type IconCatalog = Readonly<Record<string, Component>>

// Use the library's separate entry point so loading one common icon doesn't
// pull the entire catalog into the entry bundle. No global Vue registration.
export async function loadIcons(): Promise<IconCatalog> {
  return (await import('@element-plus/icons-vue/global')).icons
}

const resolved = new Map(Object.entries(builtins))

export function menuIcon(name: string): Component {
  const icon = resolved.get(name)
  if (icon) return icon
  if (!/^[A-Z][A-Za-z0-9]{0,47}$/.test(name)) return FolderOpened
  const lazy = defineAsyncComponent({
    loader: async () => {
      const icons = await loadIcons()
      return Object.hasOwn(icons, name) ? icons[name] : FolderOpened
    },
    errorComponent: FolderOpened,
  })
  resolved.set(name, lazy)
  return lazy
}
