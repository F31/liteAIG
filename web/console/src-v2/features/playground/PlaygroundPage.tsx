import { useCallback, useMemo, useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
} from "antd";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import {
  api,
  APIError,
  type PlaygroundResult,
  type RuntimeResources,
} from "../../lib/api/client";
import { useSSEStream } from "../../hooks/useSSEStream";
import { PageHeader } from "../../components/ui/PageHeader";
import { formatMoney } from "../../components/ui/MoneyDisplay";

type LogicalModel = { id: string; alias?: string };

export function PlaygroundPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const navigate = useNavigate();
  const runtime = useQuery({
    queryKey: ["v2", "runtime"],
    queryFn: () => api<RuntimeResources>("/api/admin/runtime"),
  });
  const models = (runtime.data?.logicalModels ?? []) as LogicalModel[];
  const [model, setModel] = useState<string>();
  const [input, setInput] = useState("");
  const [stream, setStream] = useState(false);
  const [runId, setRunId] = useState(0);
  const [streamText, setStreamText] = useState("");
  const [streamMeta, setStreamMeta] = useState<PlaygroundResult | null>(null);
  const [streaming, setStreaming] = useState(false);
  const [streamError, setStreamError] = useState("");
  const selectedModel = model ?? models[0]?.alias ?? models[0]?.id;

  const mutation = useMutation({
    mutationFn: () =>
      api<PlaygroundResult>("/api/admin/playground", {
        method: "POST",
        body: JSON.stringify({ model: selectedModel, input, stream: false }),
      }),
  });
  const preflightIssues = useMemo(() => {
    const issues: string[] = [];
    if (!models.length)
      issues.push(zh ? "没有可用逻辑模型" : "No logical model");
    if (!input.trim()) issues.push(zh ? "请输入请求内容" : "Input is required");
    return issues;
  }, [input, models.length, zh]);

  const onStreamEvent = useCallback(
    (event: { id: string; event: string; data: string }) => {
      if (event.event === "token") {
        try {
          const token = JSON.parse(event.data) as { delta?: string };
          if (token.delta) setStreamText((current) => current + token.delta);
        } catch {
          // Ignore malformed token frames.
        }
      } else if (event.event === "done") {
        try {
          setStreamMeta(JSON.parse(event.data) as PlaygroundResult);
        } catch {
          // Ignore malformed done frames.
        }
      } else if (event.event === "error") {
        try {
          const payload = JSON.parse(event.data) as { error?: string };
          setStreamError(
            payload.error ?? (zh ? "流式请求失败" : "Stream failed"),
          );
        } catch {
          setStreamError(event.data);
        }
      }
    },
    [zh],
  );
  useSSEStream(
    stream && runId > 0 ? "/api/admin/playground" : undefined,
    `v2-playground-${runId}`,
    onStreamEvent,
    {
      method: "POST",
      body: JSON.stringify({ model: selectedModel, input, stream: true }),
      finite: true,
      onDone: () => setStreaming(false),
      onError: (message) => {
        setStreaming(false);
        setStreamError(message);
      },
    },
  );

  const run = () => {
    if (!selectedModel || !input.trim()) return;
    if (stream) {
      setStreamText("");
      setStreamMeta(null);
      setStreamError("");
      setStreaming(true);
      setRunId((value) => value + 1);
      return;
    }
    mutation.mutate();
  };
  const result = stream ? streamMeta : (mutation.data ?? null);
  const output = stream ? streamText : (mutation.data?.output ?? "");
  const error = mutation.error;
  const requestId =
    error instanceof APIError && typeof error.params?.requestId === "string"
      ? error.params.requestId
      : "";
  const errorText =
    error instanceof APIError
      ? [error.code, error.params?.message].filter(Boolean).join(" · ")
      : error
        ? zh
          ? "请求失败"
          : "Request failed"
        : "";

  return (
    <section>
      <PageHeader
        title={zh ? "请求测试" : "Playground"}
        description={
          zh
            ? "通过真实治理链路的模型测试入口；结果进入 Requests 和记账。"
            : "Model testing through the real governance path; results are visible in Requests and accounting."
        }
      />
      <div className="v2-panel">
        <Form layout="vertical">
          <Form.Item label={zh ? "逻辑模型" : "Logical model"}>
            <Select
              value={selectedModel}
              onChange={setModel}
              options={models.map((entry) => ({
                value: entry.alias ?? entry.id,
                label: entry.alias ?? entry.id,
              }))}
              placeholder={zh ? "选择模型" : "Select a model"}
            />
          </Form.Item>
          <Form.Item label={zh ? "请求内容" : "Input"}>
            <Input.TextArea
              rows={9}
              value={input}
              onChange={(event) => setInput(event.target.value)}
              placeholder={zh ? "输入测试内容…" : "Enter a test prompt…"}
            />
          </Form.Item>
          <Space wrap>
            <Space>
              <span>{zh ? "流式" : "Stream"}</span>
              <Switch checked={stream} onChange={setStream} />
            </Space>
            <Button
              type="primary"
              onClick={run}
              loading={stream ? streaming : mutation.isPending}
              disabled={preflightIssues.length > 0}
            >
              {stream && streaming
                ? zh
                  ? "生成中…"
                  : "Streaming…"
                : zh
                  ? "运行"
                  : "Run"}
            </Button>
          </Space>
        </Form>
        {preflightIssues.length ? (
          <Alert
            style={{ marginTop: 16 }}
            type="warning"
            showIcon
            message={preflightIssues.join(" · ")}
          />
        ) : null}
      </div>

      {errorText ? (
        <Alert
          style={{ marginTop: 16 }}
          type="error"
          showIcon
          message={errorText}
          description={
            requestId ? (
              <Button
                size="small"
                onClick={() => navigate(`/requests/${requestId}`)}
              >
                {zh ? "查看请求" : "Open request"}
              </Button>
            ) : undefined
          }
        />
      ) : null}
      {streamError ? (
        <Alert
          style={{ marginTop: 16 }}
          type="error"
          showIcon
          message={streamError}
        />
      ) : null}

      {(output || result) && (
        <div className="v2-panel" style={{ marginTop: 16 }}>
          <h3 style={{ marginTop: 0 }}>{zh ? "输出" : "Output"}</h3>
          <Typography.Paragraph style={{ whiteSpace: "pre-wrap" }}>
            {output || result?.output}
            {streaming ? "▍" : ""}
          </Typography.Paragraph>
          {result ? (
            <Space wrap>
              <Tag color="blue">
                {zh ? "部署" : "Deployment"}: {result.selectedDeployment}
              </Tag>
              <Tag>
                {zh ? "Token" : "Tokens"}:{" "}
                {result.inputTokens + result.outputTokens}
              </Tag>
              <Tag>
                {zh ? "延迟" : "Latency"}: {result.latencyMS} ms
              </Tag>
              {result.cost !== undefined ? (
                <Tag>
                  {zh ? "成本" : "Cost"}:{" "}
                  {formatMoney(result.cost, "USD", i18n.language)}
                </Tag>
              ) : null}
              <Button
                size="small"
                onClick={() => navigate(`/requests/${result.requestId}`)}
              >
                {zh ? "查看请求" : "Open request"}
              </Button>
            </Space>
          ) : null}
        </div>
      )}
    </section>
  );
}

export default PlaygroundPage;
