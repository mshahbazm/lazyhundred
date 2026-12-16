import { defineManifest } from '@crxjs/vite-plugin'
import { backgroundScript, extensionManifest, panelPage } from '../../packages/extension/manifest'

// The public half of LazyHundred's signing key. With it, every production
// build — loaded unpacked or packed — gets the same extension ID,
// fnphkimcfolacbgpkgiknkjnoegnidll, which the API trusts (EXTENSION_IDS) for
// sign-in redirects and CORS. The private key is NOT in this repo
// (~/.config/lazyhundred/extension-key.pem on the release machine). The Chrome
// Web Store refuses a `key` in an upload, so `bun run zip` strips it; the
// store assigns the published ID itself. Dev builds carry no key: their ID
// comes from the folder they are loaded from.
const PUBLIC_KEY =
  'MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAuRV42fUCYMXlEzSDKCSpV54tv28hJryH6CkUQDO+UFDy7P6a15qkjc4q3mL2N2SmriwPRqO/6AC2bckLNm1IBQlkmurSNREOkZOJGq3HRc8VKMyo+BHmDsjio64qW2eBJGRdq14V7TmeLCVM/WzqYA7LVkvslMnE2BD7KhTfSU5Zyord6cpaMR4PYJB0iqVtSgGsIP1QIB7DEFiGVO2mh6NJLiFoYNhxOxmCCHS/dVXIOXr7bnzHH8yrA9oRLsuIMci3GszudtqHaMC9qcJ6HmnhiNtPezop8OsTjeAyTKwEco+5Rdnqhwwiecvj7gYCSfnO00BRb4DgSHCsCMTR9QIDAQAB'

export default defineManifest(({ mode }) => {
  const common = extensionManifest(mode)
  return {
    ...common,
    ...(mode === 'production' ? { key: PUBLIC_KEY } : {}),
    background: { service_worker: backgroundScript, type: 'module' },
    side_panel: { default_path: panelPage },
    permissions: [...common.permissions, 'sidePanel'],
  }
})
