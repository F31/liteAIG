import { useLocation } from "react-router-dom";
import { PageHeader } from "../../components/ui/PageHeader";

export function ComingSoon({ title }: { title: string }) {
  const location = useLocation();
  return (
    <section>
      <PageHeader
        title={title}
        description={`V2.0 module scaffold · ${location.pathname}`}
      />
      <div className="v2-panel v2-placeholder">
        <div>
          <strong>{title}</strong>
          <div>该模块将在后续 M2/M3/M4 垂直切片中接入真实后端契约。</div>
          <div>当前仅展示 V2 Shell 与导航入口，不提供生产 Mock。</div>
        </div>
      </div>
    </section>
  );
}
