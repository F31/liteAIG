import type { Key, ReactNode } from "react";
import { Alert, Button, Empty, Table } from "antd";
import type { TableProps } from "antd";
import { useTranslation } from "react-i18next";

type Props<T extends object> = {
  columns: TableProps<T>["columns"];
  data?: T[];
  loading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  rowKey: keyof T | ((row: T) => Key);
  pagination?: TableProps<T>["pagination"];
  emptyText?: ReactNode;
  scroll?: TableProps<T>["scroll"];
  onRow?: TableProps<T>["onRow"];
};

export function ServerDataTable<T extends object>({
  columns,
  data,
  loading,
  error,
  onRetry,
  rowKey,
  pagination = false,
  emptyText = <Empty />,
  scroll,
  onRow,
}: Props<T>) {
  const { t } = useTranslation();
  if (error) {
    return (
      <Alert
        type="error"
        showIcon
        message="Failed to load data"
        action={
          onRetry ? (
            <Button size="small" onClick={onRetry}>
              {t("common.retry")}
            </Button>
          ) : null
        }
      />
    );
  }
  return (
    <Table<T>
      rowKey={rowKey}
      columns={columns}
      dataSource={data ?? []}
      loading={loading}
      pagination={pagination}
      scroll={scroll}
      onRow={onRow}
      locale={{ emptyText }}
    />
  );
}
