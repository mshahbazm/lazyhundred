import { defineManifest } from '@crxjs/vite-plugin'
import { backgroundScript, extensionManifest, panelPage } from '../../packages/extension/manifest'
import { version } from './package.json'

export default defineManifest(({ mode }) => ({
  ...extensionManifest(mode),
  version,
  // Mozilla limits listed names to 45 characters.
  name: mode === 'production' ? 'LazyHundred – Job Search & Form Autofill' : 'LazyHundred (dev)',
  background: { scripts: [backgroundScript], type: 'module' },
  sidebar_action: {
    default_title: 'LazyHundred',
    default_panel: panelPage,
    open_at_install: false,
  },
  browser_specific_settings: {
    gecko: {
      // identity.getRedirectURL() is derived from this ID. Keep dev and release separate.
      id: mode === 'production' ? 'extension@lazyhundred.com' : 'dev@lazyhundred.com',
      strict_min_version: '140.0',
      data_collection_permissions: {
        required: [
          'personallyIdentifyingInfo', 'authenticationInfo', 'locationInfo',
          'websiteContent', 'websiteActivity', 'browsingActivity', 'searchTerms',
        ],
      },
    },
  },
}))
