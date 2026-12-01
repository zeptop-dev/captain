import { Alert, Badge, Button, Group, Select, Stack, Text } from '@mantine/core'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api } from '../lib/api'
import { when } from '../lib/format'
import { toast } from '../lib/notify'
type Mode = 'auto' | 'websocket' | 'http' | 'pull'
interface Channel { mode: Mode; active: string; reason: string; observed_at: number }
export function AgentTransportFields({ nodeID, editable }: { nodeID: number; editable: boolean }) {
 const { t } = useTranslation(), qc = useQueryClient()
 const [draft, setDraft] = useState<Mode | null>(null)
 const [now, setNow] = useState(() => Date.now())
 useEffect(() => { const timer = window.setInterval(() => setNow(Date.now()), 1000); return () => window.clearInterval(timer) }, [])
 const key = ['agent-transport', nodeID]
 const q = useQuery({ queryKey: key, queryFn: ({ signal }) => api.get<Channel>(`/api/admin/nodes/${nodeID}/agent-transport`, signal), refetchInterval: 5000, retry: false })
 const save = useMutation({ mutationFn: (mode: Mode) => api.put(`/api/admin/nodes/${nodeID}/agent-transport`, { mode }), onSuccess: () => { setDraft(null); void qc.invalidateQueries({ queryKey: key }); toast.ok(t('common.saved')) }, onError: toast.err })
 const fresh = !q.isError && q.fetchStatus !== 'paused' && navigator.onLine && !!q.data?.observed_at && now - q.data.observed_at * 1000 < 90_000 && now >= q.data.observed_at * 1000 - 30_000
 return <Stack gap="xs">
  <Group align="flex-start"><Select inputWrapperOrder={['label', 'input', 'description', 'error']} label={t('agentTransport.policy')} description={t('agentTransport.hint')} value={draft ?? q.data?.mode ?? 'auto'} onChange={value => setDraft(value as Mode)} disabled={!editable || !q.data || save.isPending} allowDeselect={false} data={(['auto', 'websocket', 'http', 'pull'] as const).map(value => ({ value, label: t(`agentTransport.modes.${value}`) }))} style={{ flex: 1 }} /><Button mt={25} disabled={!draft || draft === q.data?.mode} loading={save.isPending} onClick={() => draft && save.mutate(draft)}>{t('common.save')}</Button></Group>
  <Group><Text size="sm">{t('agentTransport.actual')}</Text><Badge color={fresh ? 'teal' : 'gray'}>{fresh && q.data?.active ? t(`agentTransport.modes.${q.data.active}`) : t('agentTransport.unknown')}</Badge></Group>
  <Text size="xs" c="dimmed">{t('agentTransport.observed', { at: q.data?.observed_at ? when(new Date(q.data.observed_at * 1000).toISOString()) : '—' })}</Text>
  {fresh && q.data?.reason && <Text size="xs" c="orange">{t(`agentTransport.reasons.${q.data.reason}`)}</Text>}
  {q.isError && <Alert color="yellow">{t('agentTransport.loadError')}</Alert>}
  {!q.data?.observed_at && <Text size="xs" c="dimmed">{t('agentTransport.upgrade')}</Text>}
 </Stack>
}
