import { panelPage } from '../../manifest'

// Gecko exposes sidebarAction instead of sidePanel. Both opening calls must
// start synchronously in the click handler, before the first await.
const sidebar = (chrome as typeof chrome & {
  sidebarAction: { open(): Promise<void>; toggle(): Promise<void> }
}).sidebarAction

if (import.meta.env.FIREFOX) {
  chrome.action.onClicked.addListener(() => void sidebar.toggle())
} else {
  chrome.runtime.onInstalled.addListener(() => {
    void chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true })
  })
}

export function openPanel(windowId: number) {
  if (import.meta.env.FIREFOX) {
    // A message from a page may lose its user gesture. In that case the
    // profile link can still open our panel in a regular extension tab.
    void sidebar.open().catch(() => chrome.tabs.create({ windowId, url: chrome.runtime.getURL(panelPage) }))
  } else {
    void chrome.sidePanel.open({ windowId }).catch((error) => console.warn('[LazyHundred] Could not open panel', error))
  }
}
