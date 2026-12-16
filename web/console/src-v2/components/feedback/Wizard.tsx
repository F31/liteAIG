import type { ReactNode } from "react";
import { Button, Space, Steps } from "antd";

export type WizardStep = {
  key: string;
  title: string;
  description?: string;
};

export function Wizard({
  steps,
  current,
  children,
  canNext = true,
  submitting,
  nextText = "Next",
  backText = "Back",
  finishText = "Finish",
  cancelText = "Cancel",
  onCancel,
  onBack,
  onNext,
  onFinish,
}: {
  steps: WizardStep[];
  current: number;
  children: ReactNode;
  canNext?: boolean;
  submitting?: boolean;
  nextText?: string;
  backText?: string;
  finishText?: string;
  cancelText?: string;
  onCancel: () => void;
  onBack: () => void;
  onNext: () => void;
  onFinish: () => void;
}) {
  const last = current >= steps.length - 1;
  return (
    <div className="v2-wizard">
      <Steps
        size="small"
        current={current}
        items={steps.map((step) => ({
          key: step.key,
          title: step.title,
          description: step.description,
        }))}
      />
      <div className="v2-wizard-body">{children}</div>
      <div className="v2-wizard-footer">
        <Space>
          <Button onClick={onCancel}>{cancelText}</Button>
          {current > 0 ? <Button onClick={onBack}>{backText}</Button> : null}
          {last ? (
            <Button
              type="primary"
              loading={submitting}
              disabled={!canNext}
              onClick={onFinish}
            >
              {finishText}
            </Button>
          ) : (
            <Button type="primary" disabled={!canNext} onClick={onNext}>
              {nextText}
            </Button>
          )}
        </Space>
      </div>
    </div>
  );
}
