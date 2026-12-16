import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Input,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  message,
} from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, APIError } from "../../lib/api/client";
import { PageHeader } from "../../components/ui/PageHeader";
import { useDraftStore } from "../../stores/draft";

type DraftSummary = {
  id: string;
  status: string;
  baseVersion: number;
  revision: number;
  updatedAt: string;
};

type DraftDetail = {
  ID: string;
  Revision: number;
  Status: string;
  Config: Record<string, unknown>;
};

type Diff = {
  path: string;
  operation: string;
  before?: string;
  after?: string;
  sensitive: boolean;
};

type VersionRow = {
  id: string;
  version: number;
  publishedBy: string;
  publishedAt: string;
};

export function ConfigPage() {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const queryClient = useQueryClient();
  const setDraftBar = useDraftStore((state) => state.setChanged);
  const clearDraftBar = useDraftStore((state) => state.clear);
  const [draftId, setDraftId] = useState<string>();
  const [editor, setEditor] = useState("");
  const [revision, setRevision] = useState(0);

  const drafts = useQuery({
    queryKey: ["v2", "config-drafts"],
    queryFn: () => api<DraftSummary[]>("/api/admin/config/drafts"),
  });
  const versions = useQuery({
    queryKey: ["v2", "config-versions"],
    queryFn: () => api<VersionRow[]>("/api/admin/config/versions"),
  });
  const detail = useQuery({
    queryKey: ["v2", "config-draft", draftId],
    queryFn: () =>
      api<DraftDetail>(
        `/api/admin/config/drafts/${encodeURIComponent(draftId!)}`,
      ),
    enabled: Boolean(draftId),
  });
  const diff = useQuery({
    queryKey: ["v2", "config-diff", draftId],
    queryFn: () =>
      api<Diff[]>(
        `/api/admin/config/drafts/${encodeURIComponent(draftId!)}/diff`,
      ),
    enabled: Boolean(draftId),
  });

  useEffect(() => {
    if (!detail.data) return;
    setEditor(JSON.stringify(detail.data.Config, null, 2));
    setRevision(detail.data.Revision);
  }, [detail.data]);

  useEffect(() => {
    if (!draftId) {
      clearDraftBar();
      return;
    }
    setDraftBar(1, zh ? "配置草稿尚未发布" : "Config draft is unpublished");
    return () => clearDraftBar();
  }, [clearDraftBar, draftId, setDraftBar, zh]);

  const errorText = (error: unknown) => {
    if (error instanceof APIError && error.code === "CAPABILITY_REQUIRED") {
      return zh
        ? "当前 Profile 不允许此配置能力"
        : "This profile does not allow the config capability";
    }
    if (error instanceof APIError && error.code === "REVISION_CONFLICT") {
      return zh ? "草稿已被更新，请重新加载" : "Draft changed; reload it";
    }
    return zh ? "操作失败" : "Operation failed";
  };

  const create = useMutation({
    mutationFn: () =>
      api<DraftDetail>("/api/admin/config/drafts", {
        method: "POST",
        body: JSON.stringify({}),
      }),
    onSuccess: (draft) => {
      setDraftId(draft.ID);
      setEditor(JSON.stringify(draft.Config, null, 2));
      setRevision(draft.Revision);
      void queryClient.invalidateQueries({ queryKey: ["v2", "config-drafts"] });
    },
    onError: (error) => message.error(errorText(error)),
  });

  const save = useMutation({
    mutationFn: () => {
      let config: Record<string, unknown>;
      try {
        config = JSON.parse(editor) as Record<string, unknown>;
      } catch {
        throw new Error("invalid-json");
      }
      if (!draftId) throw new Error("no-draft");
      return api<DraftDetail>(
        `/api/admin/config/drafts/${encodeURIComponent(draftId)}`,
        {
          method: "PUT",
          body: JSON.stringify({ revision, config }),
        },
      );
    },
    onSuccess: (draft) => {
      setRevision(draft.Revision);
      setEditor(JSON.stringify(draft.Config, null, 2));
      void diff.refetch();
      void drafts.refetch();
      message.success(zh ? "草稿已保存" : "Draft saved");
    },
    onError: (error) => {
      if (error instanceof Error && error.message === "invalid-json") {
        message.error(zh ? "JSON 格式无效" : "Invalid JSON");
        return;
      }
      message.error(errorText(error));
    },
  });

  const publish = useMutation({
    mutationFn: () => {
      if (!draftId) throw new Error("no-draft");
      return api(
        `/api/admin/config/drafts/${encodeURIComponent(draftId)}/publish`,
        {
          method: "POST",
          body: JSON.stringify({ revision }),
        },
      );
    },
    onSuccess: () => {
      clearDraftBar();
      setDraftId(undefined);
      setEditor("");
      void drafts.refetch();
      void versions.refetch();
      message.success(zh ? "配置已发布" : "Config published");
    },
    onError: (error) => message.error(errorText(error)),
  });

  const rollback = useMutation({
    mutationFn: (version: number) =>
      api("/api/admin/config/rollback", {
        method: "POST",
        body: JSON.stringify({ version }),
      }),
    onSuccess: () => {
      void versions.refetch();
      void drafts.refetch();
      message.success(zh ? "已创建回滚版本" : "Rollback version created");
    },
    onError: (error) => message.error(errorText(error)),
  });

  const diffColumns = [
    { title: zh ? "路径" : "Path", dataIndex: "path", key: "path" },
    {
      title: zh ? "操作" : "Operation",
      dataIndex: "operation",
      key: "operation",
    },
    {
      title: zh ? "变更前" : "Before",
      key: "before",
      render: (_: unknown, row: Diff) =>
        row.sensitive ? "••••••" : (row.before ?? "—"),
    },
    {
      title: zh ? "变更后" : "After",
      key: "after",
      render: (_: unknown, row: Diff) =>
        row.sensitive ? "••••••" : (row.after ?? "—"),
    },
  ];

  return (
    <section>
      <PageHeader
        title={zh ? "配置变更" : "Config changes"}
        description={
          zh
            ? "Draft → Diff → Validate → Publish；发布后生成新运行时版本。"
            : "Draft → Diff → Validate → Publish; publishing creates a new runtime version."
        }
        actions={
          <Button
            type="primary"
            loading={create.isPending}
            onClick={() => create.mutate()}
          >
            {zh ? "新建草稿" : "New draft"}
          </Button>
        }
      />

      <div className="v2-panel">
        <Space wrap>
          <Select
            style={{ minWidth: 340 }}
            placeholder={zh ? "选择草稿" : "Select draft"}
            value={draftId}
            onChange={setDraftId}
            options={(drafts.data ?? []).map((draft) => ({
              value: draft.id,
              label: `${draft.id.slice(0, 8)} · r${draft.revision} · ${draft.status}`,
            }))}
          />
          <Input
            type="number"
            style={{ width: 120 }}
            value={revision}
            onChange={(event) => setRevision(Number(event.target.value))}
            aria-label={zh ? "修订号" : "Revision"}
          />
          <Button
            loading={save.isPending}
            disabled={!draftId || !editor}
            onClick={() => save.mutate()}
          >
            {zh ? "保存草稿" : "Save"}
          </Button>
          <Button
            type="primary"
            loading={publish.isPending}
            disabled={!draftId}
            onClick={() => publish.mutate()}
          >
            {zh ? "发布" : "Publish"}
          </Button>
        </Space>
        {draftId ? (
          <Input.TextArea
            style={{ marginTop: 16, fontFamily: "ui-monospace, monospace" }}
            rows={14}
            value={editor}
            onChange={(event) => setEditor(event.target.value)}
            aria-label={zh ? "草稿 JSON" : "Draft JSON"}
            spellCheck={false}
          />
        ) : (
          <Alert
            style={{ marginTop: 16 }}
            type="info"
            showIcon
            message={
              zh
                ? "选择一个草稿，或新建草稿后编辑。"
                : "Select a draft or create a new one to edit."
            }
          />
        )}
      </div>

      <div className="v2-panel" style={{ marginTop: 16, padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "变更 Diff" : "Draft diff"}</h3>
        </div>
        <Table<Diff>
          rowKey="path"
          columns={diffColumns}
          dataSource={diff.data ?? []}
          loading={diff.isLoading}
          pagination={false}
          locale={{ emptyText: zh ? "暂无差异" : "No differences" }}
        />
      </div>

      <div className="v2-panel" style={{ marginTop: 16, padding: 0 }}>
        <div style={{ padding: "16px 19px" }}>
          <h3 style={{ margin: 0 }}>{zh ? "配置版本" : "Config versions"}</h3>
        </div>
        <Table<VersionRow>
          rowKey="id"
          dataSource={versions.data ?? []}
          loading={versions.isLoading}
          pagination={false}
          columns={[
            { title: "ID", dataIndex: "id", key: "id" },
            {
              title: zh ? "版本" : "Version",
              dataIndex: "version",
              key: "version",
              render: (value: number) => <Tag color="blue">v{value}</Tag>,
            },
            {
              title: zh ? "发布者" : "Published by",
              dataIndex: "publishedBy",
              key: "publishedBy",
            },
            {
              title: zh ? "发布时间" : "Published at",
              dataIndex: "publishedAt",
              key: "publishedAt",
            },
            {
              title: zh ? "操作" : "Actions",
              key: "actions",
              render: (_, row) => (
                <Popconfirm
                  title={
                    zh
                      ? "回滚将创建新版本，确认？"
                      : "Rollback creates a new version. Continue?"
                  }
                  onConfirm={() => rollback.mutate(row.version)}
                >
                  <Button size="small">{zh ? "回滚" : "Rollback"}</Button>
                </Popconfirm>
              ),
            },
          ]}
        />
      </div>
    </section>
  );
}

export default ConfigPage;
