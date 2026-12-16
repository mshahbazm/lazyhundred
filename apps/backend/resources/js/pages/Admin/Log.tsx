/** Admin: every change staff made (admins, plans, data keys), newest first. */
import { ScrollTextIcon } from 'lucide-react'
import { ListPage } from '@/components/admin/list-page'
import { LogTable } from '@/components/admin/log-table'
import { useT } from '@/i18n'
import type { ListPage as Page, LogEntry } from '@/types/admin'

export default function AdminLog({ rows }: { rows: Page<LogEntry> }) {
  const t = useT()
  return (
    <ListPage
      rows={rows}
      filtered={false}
      empty={{ title: t.admin.log.empty, body: t.admin.log.emptyBody, icon: <ScrollTextIcon /> }}
    >
      {(rows) => <LogTable rows={rows} />}
    </ListPage>
  )
}

AdminLog.layout = { fill: true }
