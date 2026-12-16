import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Button,
  Form,
  Input,
  InputNumber,
  message,
  Modal,
  Select,
  Space,
  Tag,
  Typography,
} from "antd";
import { api } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { ServerDataTable } from "../../components/tables/ServerDataTable";
import { FormDrawer } from "../../components/feedback/FormDrawer";
import { useV2Scope } from "../../hooks/useScope";

type PricingRate = {
  model: string;
  logicalModel?: string;
  deploymentId?: string;
  currency: string;
  inputPerMillion: number;
  outputPerMillion: number;
  cacheReadPerMillion: number;
  cacheWritePerMillion: number;
};
type PricingReference = { version: string; rates: PricingRate[] };
type LogicalModel = { id: string; alias?: string };
type PricingVersion = {
  id: string;
  kind: string;
  version: number;
  status: string;
  currency: string;
  rates?: PricingRate[];
  createdAt: string;
  effectiveFrom?: string;
  effectiveTo?: string;
};
type VersionInput = {
  currency: string;
  rates: PricingRate[];
};
type PreviewInput = {
  logicalModel: string;
  inputTokens: number;
  outputTokens: number;
  cacheReadTokens: number;
  cacheWriteTokens: number;
};
type PreviewView = {
  logicalModel: string;
  upstreamModel: string;
  currency: string;
  pricingVersion: string;
  cost: number;
};

const rate = (value: number) =>
  new Intl.NumberFormat(undefined, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(value ?? 0);

const timeText = (value?: string) =>
  value ? new Date(value).toLocaleString() : "—";

export function PricingPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const scope = useV2Scope();
  const [form] = Form.useForm<PreviewInput>();
  const [kind, setKind] = useState("reference");
  const [selectedVersion, setSelectedVersion] = useState<PricingVersion | null>(
    null,
  );
  const pricing = useQuery({
    queryKey: ["v2", "pricing-reference"],
    queryFn: () => api<PricingReference>("/api/admin/pricing/reference"),
  });
  const runtime = useQuery({
    queryKey: ["v2", "pricing-runtime"],
    queryFn: () =>
      api<{ logicalModels?: LogicalModel[] }>("/api/admin/runtime"),
  });
  const preview = useMutation({
    mutationFn: (values: PreviewInput) =>
      api<PreviewView>("/api/admin/pricing/preview", {
        method: "POST",
        body: JSON.stringify({
          ...values,
          kind,
          projectId: scope.project === "all" ? "" : scope.project,
        }),
      }),
  });
  const [versionOpen, setVersionOpen] = useState(false);
  const [versionForm] = Form.useForm<VersionInput>();
  const versions = useQuery({
    queryKey: ["v2", "pricing-versions", kind],
    queryFn: () =>
      api<PricingVersion[]>(
        `/api/admin/pricing/versions?kind=${encodeURIComponent(kind)}`,
      ),
  });
  const activateVersion = useMutation({
    mutationFn: (id: string) =>
      api(`/api/admin/pricing/versions/${encodeURIComponent(id)}/activate`, {
        method: "POST",
        body: JSON.stringify({ kind }),
      }),
    onSuccess: () => {
      void versions.refetch();
      void pricing.refetch();
      message.success(zh ? "价格版本已切换" : "Price version activated");
    },
    onError: () => message.error(zh ? "版本切换失败" : "Activation failed"),
  });
  const kindLabel =
    kind === "procurement"
      ? zh
        ? "采购价"
        : "Procurement"
      : kind === "selling"
        ? zh
          ? "销售价"
          : "Selling"
        : zh
          ? "参考价"
          : "Reference";
  const activeVersion = versions.data?.find(
    (version) => version.status === "active",
  );
  const usingBuiltInReference = kind === "reference" && !activeVersion;
  const activeRates = usingBuiltInReference
    ? (pricing.data?.rates ?? [])
    : (activeVersion?.rates ?? []);
  const activeLabel = usingBuiltInReference
    ? (pricing.data?.version ?? "reference")
    : activeVersion
      ? `v${activeVersion.version}`
      : "—";
  const rateColumns = [
    { title: zh ? "模型" : "Model", dataIndex: "model", key: "model" },
    {
      title: zh ? "币种" : "Currency",
      dataIndex: "currency",
      key: "currency",
      render: (value: string) => <Tag>{value}</Tag>,
    },
    {
      title: zh ? "输入 / 百万 Token" : "Input / 1M",
      dataIndex: "inputPerMillion",
      key: "inputPerMillion",
      render: (value: number) => rate(value),
    },
    {
      title: zh ? "输出 / 百万 Token" : "Output / 1M",
      dataIndex: "outputPerMillion",
      key: "outputPerMillion",
      render: (value: number) => rate(value),
    },
    {
      title: zh ? "Cache 读 / 1M" : "Cache read / 1M",
      dataIndex: "cacheReadPerMillion",
      key: "cacheReadPerMillion",
      render: (value: number) => rate(value),
    },
    {
      title: zh ? "Cache 写 / 1M" : "Cache write / 1M",
      dataIndex: "cacheWritePerMillion",
      key: "cacheWritePerMillion",
      render: (value: number) => rate(value),
    },
  ];
  const createVersion = useMutation({
    mutationFn: (values: VersionInput) =>
      api<PricingVersion>("/api/admin/pricing/versions", {
        method: "POST",
        body: JSON.stringify({ kind, ...values }),
      }),
    onSuccess: () => {
      setVersionOpen(false);
      versionForm.resetFields();
      void versions.refetch();
      void pricing.refetch();
      message.success(zh ? "价格版本已创建" : "Price version created");
    },
    onError: () =>
      message.error(zh ? "创建价格版本失败" : "Create price version failed"),
  });

  return (
    <section>
      <PageHeader
        title={zh ? "价格管理" : "Pricing management"}
        description={
          zh
            ? "按价格类型查看当前生效版本；版本不可变，新建并启用会归档旧版本。采购价用于成本，销售价用于计费与毛利，项目协议价在项目中心维护。"
            : "Active price versions by kind. Versions are immutable; creating and activating a new version archives the previous one. Procurement feeds cost, selling feeds billing and margin, and project overrides live in Projects."
        }
        actions={
          <Space wrap>
            <Select
              value={kind}
              onChange={setKind}
              style={{ width: 160 }}
              options={[
                { value: "reference", label: zh ? "参考价" : "Reference" },
                { value: "procurement", label: zh ? "采购价" : "Procurement" },
                { value: "selling", label: zh ? "销售价" : "Selling" },
              ]}
            />
            <Tag color="blue">
              {kindLabel} · {activeLabel}
            </Tag>
            <Button type="primary" onClick={() => setVersionOpen(true)}>
              {zh ? "新建价格版本" : "New price version"}
            </Button>
          </Space>
        }
      />
      <div className="v2-panel" style={{ padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>
            {zh ? `${kindLabel}当前生效价格` : `${kindLabel} active prices`}
          </h3>
        </div>
        <ServerDataTable<PricingRate>
          rowKey={(row) => `${row.model}/${row.currency}`}
          data={activeRates}
          loading={
            versions.isLoading || (usingBuiltInReference && pricing.isLoading)
          }
          error={
            usingBuiltInReference && pricing.isError ? pricing.error : undefined
          }
          onRetry={() =>
            usingBuiltInReference
              ? void pricing.refetch()
              : void versions.refetch()
          }
          pagination={false}
          emptyText={
            zh ? "该价格类型暂无生效版本" : "No active version for this kind"
          }
          columns={rateColumns}
        />
      </div>
      <div className="v2-panel" style={{ padding: 0, marginTop: 16 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>
            {zh ? `${kindLabel}版本` : `${kindLabel} versions`}
          </h3>
        </div>
        <ServerDataTable<PricingVersion>
          rowKey="id"
          data={versions.data}
          loading={versions.isLoading}
          error={versions.isError ? versions.error : undefined}
          onRetry={() => void versions.refetch()}
          pagination={false}
          columns={[
            {
              title: zh ? "版本" : "Version",
              dataIndex: "version",
              key: "version",
              render: (value: number) => <Tag color="blue">v{value}</Tag>,
            },
            {
              title: zh ? "状态" : "Status",
              dataIndex: "status",
              key: "status",
              render: (value: string) => (
                <Tag color={value === "active" ? "green" : "default"}>
                  {value}
                </Tag>
              ),
            },
            {
              title: zh ? "币种" : "Currency",
              dataIndex: "currency",
              key: "currency",
            },
            {
              title: zh ? "费率数" : "Rates",
              dataIndex: "rates",
              key: "rates",
              render: (value?: PricingRate[]) => value?.length ?? 0,
            },
            {
              title: zh ? "生效开始" : "Effective from",
              dataIndex: "effectiveFrom",
              key: "effectiveFrom",
              render: (value?: string) => timeText(value),
            },
            {
              title: zh ? "生效结束" : "Effective to",
              dataIndex: "effectiveTo",
              key: "effectiveTo",
              render: (value?: string) =>
                value ? timeText(value) : zh ? "当前生效" : "Current",
            },
            {
              title: zh ? "操作" : "Actions",
              key: "actions",
              render: (_: unknown, row: PricingVersion) => (
                <Space>
                  <Button type="link" onClick={() => setSelectedVersion(row)}>
                    {zh ? "查看费率" : "View rates"}
                  </Button>
                  {row.status === "archived" ? (
                    <Button
                      type="link"
                      loading={activateVersion.isPending}
                      onClick={() => activateVersion.mutate(row.id)}
                    >
                      {zh ? "启用" : "Activate"}
                    </Button>
                  ) : null}
                </Space>
              ),
            },
          ]}
        />
      </div>
      <div className="v2-panel" style={{ marginTop: 16 }}>
        <h3 style={{ marginTop: 0 }}>{zh ? "定价预演" : "Pricing preview"}</h3>
        <Form<PreviewInput>
          form={form}
          layout="inline"
          initialValues={{
            inputTokens: 100000,
            outputTokens: 20000,
            cacheReadTokens: 0,
            cacheWriteTokens: 0,
          }}
          onFinish={(values) => preview.mutate(values)}
        >
          <Form.Item
            name="logicalModel"
            label={zh ? "逻辑模型" : "Logical model"}
            rules={[{ required: true }]}
          >
            <Select
              style={{ width: 190 }}
              options={(
                (runtime.data?.logicalModels ?? []) as LogicalModel[]
              ).map((model) => ({
                value: model.alias ?? model.id,
                label: model.alias ?? model.id,
              }))}
            />
          </Form.Item>
          <Form.Item name="inputTokens" label={i18n.t("fields.input")}>
            <InputNumber min={0} />
          </Form.Item>
          <Form.Item name="outputTokens" label={i18n.t("fields.output")}>
            <InputNumber min={0} />
          </Form.Item>
          <Form.Item name="cacheReadTokens" label={i18n.t("fields.cacheRead")}>
            <InputNumber min={0} />
          </Form.Item>
          <Form.Item
            name="cacheWriteTokens"
            label={i18n.t("fields.cacheWrite")}
          >
            <InputNumber min={0} />
          </Form.Item>
          <Form.Item>
            <Button
              type="primary"
              htmlType="submit"
              loading={preview.isPending}
            >
              {zh ? "预演" : "Preview"}
            </Button>
          </Form.Item>
        </Form>
        {preview.isError ? (
          <Typography.Text type="danger">
            {zh
              ? "无法解析模型或缺少该类型价格"
              : "Model or price for this kind is unavailable"}
          </Typography.Text>
        ) : null}
        {preview.data ? (
          <Space style={{ marginTop: 16 }} wrap>
            <Tag color="blue">{preview.data.upstreamModel}</Tag>
            <Tag>{preview.data.pricingVersion}</Tag>
            <Typography.Text strong>
              {zh ? "预估成本" : "Estimated cost"}:{" "}
              {preview.data.cost.toFixed(2)} {preview.data.currency}
            </Typography.Text>
          </Space>
        ) : null}
        <Typography.Paragraph
          type="secondary"
          style={{ marginBottom: 0, marginTop: 16 }}
        >
          {zh
            ? "预演使用当前逻辑模型、路由和所选价格类型；销售价会优先应用项目价格覆盖。"
            : "Preview uses the current logical model route and the selected price kind. Selling-price preview applies project overrides first."}
        </Typography.Paragraph>
      </div>

      <FormDrawer<VersionInput>
        open={versionOpen}
        title={
          zh ? `新建${kindLabel}版本` : `New ${kindLabel.toLowerCase()} version`
        }
        form={versionForm}
        submitting={createVersion.isPending}
        submitText={zh ? "创建并启用" : "Create & activate"}
        cancelText={zh ? "取消" : "Cancel"}
        width={720}
        onClose={() => setVersionOpen(false)}
        onSubmit={(values) => createVersion.mutate(values)}
      >
        <Form.Item
          name="currency"
          label={zh ? "币种" : "Currency"}
          initialValue="USD"
        >
          <Select
            options={["USD", "CNY", "EUR", "JPY", "GBP"].map((value) => ({
              value,
              label: value,
            }))}
          />
        </Form.Item>
        <Form.List
          name="rates"
          initialValue={[
            {
              model: "",
              currency: "USD",
              inputPerMillion: 0,
              outputPerMillion: 0,
              cacheReadPerMillion: 0,
              cacheWritePerMillion: 0,
            },
          ]}
        >
          {(fields, { add, remove }) => (
            <>
              {fields.map((field) => (
                <Space
                  key={field.key}
                  align="baseline"
                  wrap
                  style={{ display: "flex" }}
                >
                  <Form.Item
                    name={[field.name, "model"]}
                    label={zh ? "模型" : "Model"}
                    rules={[{ required: true }]}
                  >
                    <Input style={{ width: 150 }} />
                  </Form.Item>
                  <Form.Item
                    name={[field.name, "currency"]}
                    label={zh ? "币种" : "Currency"}
                  >
                    <Select
                      style={{ width: 90 }}
                      options={["USD", "CNY", "EUR", "JPY", "GBP"].map(
                        (value) => ({
                          value,
                          label: value,
                        }),
                      )}
                    />
                  </Form.Item>
                  <Form.Item
                    name={[field.name, "inputPerMillion"]}
                    label={i18n.t("fields.inputPerMillion")}
                  >
                    <InputNumber min={0} />
                  </Form.Item>
                  <Form.Item
                    name={[field.name, "outputPerMillion"]}
                    label={i18n.t("fields.outputPerMillion")}
                  >
                    <InputNumber min={0} />
                  </Form.Item>
                  <Form.Item
                    name={[field.name, "cacheReadPerMillion"]}
                    label={i18n.t("fields.cacheReadPerMillion")}
                  >
                    <InputNumber min={0} />
                  </Form.Item>
                  <Form.Item
                    name={[field.name, "cacheWritePerMillion"]}
                    label={i18n.t("fields.cacheWritePerMillion")}
                  >
                    <InputNumber min={0} />
                  </Form.Item>
                  <Button danger onClick={() => remove(field.name)}>
                    {zh ? "删除" : "Remove"}
                  </Button>
                </Space>
              ))}
              <Button onClick={() => add()} block>
                {zh ? "添加模型费率" : "Add model rate"}
              </Button>
            </>
          )}
        </Form.List>
      </FormDrawer>

      <Modal
        open={selectedVersion !== null}
        title={
          selectedVersion
            ? zh
              ? `${kindLabel} v${selectedVersion.version}`
              : `${kindLabel} v${selectedVersion.version}`
            : ""
        }
        width={920}
        footer={
          <Button onClick={() => setSelectedVersion(null)}>
            {zh ? "关闭" : "Close"}
          </Button>
        }
        onCancel={() => setSelectedVersion(null)}
      >
        {selectedVersion ? (
          <>
            <Space wrap style={{ marginBottom: 16 }}>
              <Tag
                color={
                  selectedVersion.status === "active" ? "green" : "default"
                }
              >
                {selectedVersion.status}
              </Tag>
              <Tag>{selectedVersion.currency}</Tag>
              <Typography.Text type="secondary">
                {zh ? "生效开始" : "Effective from"}:{" "}
                {timeText(selectedVersion.effectiveFrom)}
              </Typography.Text>
              <Typography.Text type="secondary">
                {zh ? "生效结束" : "Effective to"}:{" "}
                {selectedVersion.effectiveTo
                  ? timeText(selectedVersion.effectiveTo)
                  : zh
                    ? "当前生效"
                    : "Current"}
              </Typography.Text>
            </Space>
            <ServerDataTable<PricingRate>
              rowKey={(row) => `${row.model}/${row.currency}`}
              data={selectedVersion.rates ?? []}
              pagination={false}
              emptyText={zh ? "该版本没有费率" : "No rates in this version"}
              columns={rateColumns}
            />
          </>
        ) : null}
      </Modal>
    </section>
  );
}

export default PricingPage;
