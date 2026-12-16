/** Find jobs / Saved: the two views of the Jobs page, as links (each its own address). */
import { Link } from '@inertiajs/react'
import { BookmarkIcon, SearchIcon } from 'lucide-react'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useT } from '@/i18n'
import { pageHref } from '@/lib/me'

export function JobTabs({ current }: { current: 'find' | 'saved' }) {
  const t = useT().jobs
  return (
    <Tabs value={current}>
      <TabsList>
        <TabsTrigger value="find" className="px-3" nativeButton={false} render={<Link href={pageHref('/jobs')} />}>
          <SearchIcon />
          {t.tabs.find}
        </TabsTrigger>
        <TabsTrigger
          value="saved"
          className="px-3"
          nativeButton={false}
          render={<Link href={pageHref('/jobs/saved')} />}
        >
          <BookmarkIcon />
          {t.tabs.saved}
        </TabsTrigger>
      </TabsList>
    </Tabs>
  )
}
