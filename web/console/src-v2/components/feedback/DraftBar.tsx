import { Button, Space, Tag } from "antd";
import { useTranslation } from "react-i18next";

export function DraftBar({
  count,
  label,
  onReview,
  onDiscard,
  onPublish,
  busy,
}: {
  count: number;
  label: string;
  onReview: () => void;
  onDiscard: () => void;
  onPublish: () => void;
  busy?: boolean;
}) {
  const { t } = useTranslation();
  if (count <= 0) return null;
  return (
    <div className="v2-draftbar" role="status" aria-live="polite">
      <div className="v2-draftbar-info">
        <Tag color="blue">{count}</Tag>
        <strong>{label}</strong>
      </div>
      <Space>
        <Button onClick={onReview}>{t("common.review")}</Button>
        <Button onClick={onDiscard}>{t("common.discard")}</Button>
        <Button type="primary" loading={busy} onClick={onPublish}>
          {t("common.publish")}
        </Button>
      </Space>
    </div>
  );
}
