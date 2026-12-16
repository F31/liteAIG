import { useRef, useState } from "react";
import { Badge, Button, Empty, List, Space, Tag } from "antd";
import { useSSEStream } from "../../hooks/useSSEStream";

type LiveSummary = {
  requestId: string;
  outcome: string;
  deploymentId: string;
  latencyMS: number;
};

export function LiveTailPanel({ zh }: { zh: boolean }) {
  const [events, setEvents] = useState<LiveSummary[]>([]);
  const [connected, setConnected] = useState(false);
  const [paused, setPaused] = useState(false);
  const pausedRef = useRef(false);

  useSSEStream(
    "/api/admin/live",
    "v2-live",
    (event) => {
      if (pausedRef.current || event.event !== "request.summary") return;
      try {
        const summary = JSON.parse(event.data) as LiveSummary;
        setEvents((current) => [summary, ...current].slice(0, 50));
      } catch {
        // Ignore malformed summaries; never render arbitrary event bodies.
      }
    },
    { onStateChange: setConnected },
  );

  const togglePaused = () => {
    pausedRef.current = !paused;
    setPaused((value) => !value);
  };

  return (
    <div className="v2-panel" style={{ marginTop: 16 }} aria-live="polite">
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          gap: 12,
          marginBottom: 12,
        }}
      >
        <Space>
          <h3 style={{ margin: 0 }}>{zh ? "实时摘要" : "Live tail"}</h3>
          <Badge
            status={connected ? "success" : "warning"}
            text={
              connected
                ? zh
                  ? "已连接"
                  : "Connected"
                : zh
                  ? "重连中"
                  : "Reconnecting"
            }
          />
        </Space>
        <Space>
          <Button size="small" onClick={togglePaused}>
            {paused ? (zh ? "继续" : "Resume") : zh ? "暂停" : "Pause"}
          </Button>
          <Button size="small" onClick={() => setEvents([])}>
            {zh ? "清空" : "Clear"}
          </Button>
        </Space>
      </div>
      <p style={{ marginTop: 0, color: "var(--v2-muted)" }}>
        {zh
          ? "仅推送授权范围内的请求摘要，不包含 Prompt、响应正文或密钥。"
          : "Only authorized request summaries are streamed; prompts, response bodies and secrets are excluded."}
      </p>
      {events.length ? (
        <List
          size="small"
          dataSource={events}
          renderItem={(item) => (
            <List.Item>
              <List.Item.Meta
                title={
                  <Space>
                    <span>{item.requestId}</span>
                    <Tag
                      color={item.outcome === "success" ? "green" : "default"}
                    >
                      {item.outcome}
                    </Tag>
                  </Space>
                }
                description={`${item.deploymentId} · ${item.latencyMS} ms`}
              />
            </List.Item>
          )}
        />
      ) : (
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description={
            zh ? "等待实时请求摘要" : "Waiting for live request summaries"
          }
        />
      )}
    </div>
  );
}
