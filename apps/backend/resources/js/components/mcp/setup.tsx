import { CopyBlock } from '@/components/app/copy-block'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useT } from '@/i18n'
import { ClaudeLogo, CodexLogo, CursorLogo, OtherAppsLogo } from './app-logos'

export function McpSetup({ mcpUrl }: { mcpUrl: string }) {
  const { mcp: t } = useT()
  const clients = [
    { id: 'claude', name: t.appClaude, Logo: ClaudeLogo },
    { id: 'codex', name: t.appCodex, Logo: CodexLogo },
    { id: 'cursor', name: t.appCursor, Logo: CursorLogo },
    { id: 'other', name: t.appOther, Logo: OtherAppsLogo },
  ]
  const cursorConfig = btoa(JSON.stringify({ url: mcpUrl }))
  const cursorLink = `cursor://anysphere.cursor-deeplink/mcp/install?name=lazyhundred&config=${cursorConfig}`

  return (
    <>
      <section className="border-t pt-7">
        <h2 id="mcp-setup" className="mb-4 text-lg font-semibold tracking-tight">
          {t.setup}
        </h2>
        <Tabs defaultValue="claude" className="gap-5">
          <TabsList aria-labelledby="mcp-setup" className="h-auto! max-w-full flex-wrap justify-start">
            {clients.map(({ id, name, Logo }) => (
              <TabsTrigger key={id} value={id} className="h-auto flex-none gap-2 px-3 py-2">
                <Logo />
                {name}
              </TabsTrigger>
            ))}
          </TabsList>
          <TabsContent value="claude" className="space-y-3 leading-relaxed">
            <p>{t.runThis}</p>
            <CopyBlock text={`claude mcp add --scope user --transport http lazyhundred ${mcpUrl}`} kind="command" />
            <p>{t.claudeSignIn}</p>
          </TabsContent>
          <TabsContent value="codex" className="space-y-3 leading-relaxed">
            <p>{t.runThis}</p>
            <CopyBlock text={`codex mcp add lazyhundred --url ${mcpUrl}`} kind="command" />
            <p>{t.codexSignIn}</p>
            <CopyBlock text="codex mcp login lazyhundred" kind="command" />
          </TabsContent>
          <TabsContent value="cursor" className="space-y-3 leading-relaxed">
            <Button nativeButton={false} render={<a href={cursorLink} />}>
              <CursorLogo />
              {t.cursorInstall}
            </Button>
            <p>{t.cursorSignIn}</p>
          </TabsContent>
          <TabsContent value="other" className="leading-relaxed">
            <p>{t.otherBody}</p>
          </TabsContent>
        </Tabs>
      </section>
      <section className="mt-8 space-y-3 border-t pt-7">
        <h2 className="text-lg font-semibold tracking-tight">{t.test}</h2>
        <p className="text-sm text-muted-foreground">{t.testHint}</p>
        <CopyBlock text={t.example} kind="prompt" />
      </section>
    </>
  )
}
