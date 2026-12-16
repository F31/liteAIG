import type { FormInstance } from "antd";
import { Button, Drawer, Form, Space } from "antd";
import type { ReactNode } from "react";

export function FormDrawer<Values extends object>({
  open,
  title,
  form,
  children,
  submitting,
  submitText,
  cancelText,
  onClose,
  onSubmit,
  width = 520,
}: {
  open: boolean;
  title: string;
  form: FormInstance<Values>;
  children: ReactNode;
  submitting?: boolean;
  submitText: string;
  cancelText: string;
  onClose: () => void;
  onSubmit: (values: Values) => void | Promise<void>;
  width?: number;
}) {
  return (
    <Drawer
      open={open}
      title={title}
      width={width}
      onClose={onClose}
      destroyOnHidden
      footer={
        <Space style={{ display: "flex", justifyContent: "flex-end" }}>
          <Button onClick={onClose}>{cancelText}</Button>
          <Button
            type="primary"
            loading={submitting}
            onClick={() => form.submit()}
          >
            {submitText}
          </Button>
        </Space>
      }
    >
      <Form form={form} layout="vertical" onFinish={onSubmit}>
        {children}
      </Form>
    </Drawer>
  );
}
