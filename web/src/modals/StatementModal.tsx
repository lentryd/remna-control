import type { MRT_ColumnDef } from '@kastov/mantine-react-table-open'
import { Alert, Button, Group, Stack, Text } from '@mantine/core'
import { IconDownload, IconReceipt2 } from '@tabler/icons-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { api } from '@/api/client'
import { useCompanyStatement } from '@/api/hooks'
import type { StatementLine } from '@/api/types'
import i18n from '@/app/i18n/i18n'
import { fmtDate, fmtDateTime, fmtMoney, lastDayOf } from '@/components/format'
import { errorText, notifyError } from '@/components/notify'
import { Money } from '@/components/ui'
import { LoadingScreen } from '@shared/ui/loading-screen'
import { DataTableCard } from '@shared/ui/table'

import { openModal } from './open'

// openStatementModal shows one company statement: a row per employee, with
// their tariff segments inside.
export function openStatementModal(companyId: number, statementId: number) {
    openModal({ icon: IconReceipt2, color: 'orange', title: i18n.t('companies.statement') }, () => <StatementView companyId={companyId} statementId={statementId} />, '1000px')
}

const num = (v: string) => (
    <Text className="num" size="sm">
        {v}
    </Text>
)

// Row is an employee's totals (with subRows) or one of their segments.
interface Row {
    username: string
    label: string
    days: number
    amount: number
    line?: StatementLine
    subRows?: Row[]
}

function byEmployee(lines: StatementLine[]): Row[] {
    const groups = new Map<number | string, Row & { subRows: Row[] }>()
    for (const line of lines) {
        const key = line.member_id ?? line.username
        let g = groups.get(key)
        if (!g) {
            g = { username: line.username, label: line.label ?? '', days: 0, amount: 0, subRows: [] }
            groups.set(key, g)
        }
        g.days += line.days
        g.amount += line.amount
        g.subRows.push({ username: '', label: '', days: line.days, amount: line.amount, line })
    }
    return [...groups.values()]
}

export function StatementView({ companyId, statementId }: { companyId: number; statementId: number }) {
    const { t } = useTranslation()
    const { data, isPending, error } = useCompanyStatement(companyId, statementId)
    const rows = useMemo(() => byEmployee(data?.lines ?? []), [data])
    const columns = useMemo<MRT_ColumnDef<Row>[]>(
        () => [
            {
                accessorKey: 'username',
                header: t('companies.username'),
                size: 260,
                Cell: ({ row }) =>
                    row.original.line ? null : (
                        <div>
                            <Text fw={500} size="sm">
                                {row.original.username}
                            </Text>
                            {row.original.label && (
                                <Text c="dimmed" size="xs">
                                    {row.original.label}
                                </Text>
                            )}
                        </div>
                    )
            },
            { id: 'tariff_name', header: t('companies.tariff'), size: 110, accessorFn: (r) => r.line?.tariff_name ?? '' },
            {
                id: 'dates',
                header: t('companies.dates'),
                size: 180,
                accessorFn: (r) => r.line?.from ?? '',
                Cell: ({ row: { original: r } }) => (r.line ? num(`${fmtDate(r.line.from)} → ${fmtDate(lastDayOf(r.line.to))}`) : null)
            },
            { accessorKey: 'days', header: t('companies.days'), size: 70, Cell: ({ row: { original: r } }) => num(r.line ? `${r.days} / ${r.line.days_in_period}` : String(r.days)) },
            { id: 'monthly_price', header: t('companies.price_month'), size: 100, accessorFn: (r) => r.line?.monthly_price, Cell: ({ row: { original: r } }) => (r.line ? num(fmtMoney(r.line.monthly_price, 2)) : null) },
            {
                accessorKey: 'amount',
                header: t('customer.col_amount'),
                size: 100,
                Cell: ({ row: { original: r } }) => (
                    <Text className="num" fw={r.line ? 400 : 600} size="sm">
                        {fmtMoney(r.amount, 2)}
                    </Text>
                )
            }
        ],
        [t]
    )
    if (isPending) return <LoadingScreen height="30vh" />
    if (error || !data) return <Alert color="red">{error ? errorText(error) : t('errors.company.not_found')}</Alert>
    return (
        <Stack gap="md">
            <Group gap="xl">
                <div>
                    <Text c="dimmed" size="xs">
                        {t('companies.period')}
                    </Text>
                    <Text className="num" fw={500}>
                        {fmtDate(data.period_from)} → {fmtDate(lastDayOf(data.period_to))}
                    </Text>
                </div>
                <div>
                    <Text c="dimmed" size="xs">
                        {t('companies.total')}
                    </Text>
                    <Text fw={600}>
                        <Money digits={2} value={data.total} />
                    </Text>
                </div>
                <div>
                    <Text c="dimmed" size="xs">
                        {t('companies.generated')}
                    </Text>
                    <Text size="sm">
                        {fmtDateTime(data.created_at)} · {data.generated_by}
                    </Text>
                </div>
                <Button
                    leftSection={<IconDownload size={16} />}
                    ml="auto"
                    onClick={() => api.download(`companies/${companyId}/statements/${statementId}/export?lang=${i18n.resolvedLanguage}`, 'statement.xlsx').catch(notifyError)}
                    variant="default"
                >
                    {t('companies.export_xlsx')}
                </Button>
            </Group>
            <DataTableCard
                compact
                columns={columns}
                data={rows}
                displayColumnDefOptions={{ 'mrt-row-expand': { header: '', size: 40 } }}
                enableExpanding
                getSubRows={(r) => r.subRows}
                // segments have nothing to expand
                mantineExpandButtonProps={({ row }) => ({ style: row.getCanExpand() ? {} : { visibility: 'hidden' } })}
                storageKey="company-statement-groups"
            />
        </Stack>
    )
}
