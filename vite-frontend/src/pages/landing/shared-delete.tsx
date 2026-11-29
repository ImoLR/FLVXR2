import { useState } from "react";
import { Trash2 } from "lucide-react";
import toast from "react-hot-toast";

import { LandingServer, deleteSharedLandingServer } from "@/api/landing";
import { Button } from "@/shadcn-bridge/heroui/button";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";

// Plan 338: 「删除」 on a 妙妙屋 shared server whose share is over (revoked)
// and that nothing uses (no node, no chain forward). Admin only; the server
// list marks the eligible rows (deletable), every other row is unchanged.
export function SharedDeleteButton({
  server,
  onPress,
}: {
  server: LandingServer;
  onPress: () => void;
}) {
  if (!server.deletable) return null;

  return (
    <Button
      color="danger"
      data-shared-delete={server.id}
      size="sm"
      startContent={<Trash2 size={14} />}
      title="妙妙屋已收回这个共享，也没有节点在用：可以删除这条服务器记录"
      variant="flat"
      onPress={onPress}
    >
      删除
    </Button>
  );
}

export function SharedDeleteDialog({
  server,
  onClose,
  onDeleted,
}: {
  server: LandingServer | null;
  onClose: () => void;
  onDeleted: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const users = server?.deleteGrants?.users ?? 0;
  const groups = server?.deleteGrants?.groups ?? 0;
  const close = () => {
    setError("");
    onClose();
  };

  return (
    <Modal isOpen={Boolean(server)} onClose={close}>
      <ModalContent className="flvx-landing" data-shared-delete-dialog="">
        <ModalHeader>删除共享服务器</ModalHeader>
        <ModalBody>
          <p>
            删除妙妙屋共享服务器「{server?.name}
            」。妙妙屋那边已收回这个共享，这台服务器上也没有节点。
          </p>
          <ul className="mt-2 list-disc space-y-1 pl-5 text-sm">
            <li>服务器这条记录（落地页不再显示）</li>
            <li>
              授权：{users} 个用户、{groups}{" "}
              个用户组（这些用户的「我的节点」不再显示它）
            </li>
            <li>用户在这台服务器上的限额 / 流量池设置</li>
          </ul>
          <p className="mt-2 text-sm text-default-500">
            保留：流量统计和扫描记录。删除后不能恢复。
          </p>
          {error && <p className="mt-3 text-danger">{error}</p>}
        </ModalBody>
        <ModalFooter>
          <Button color="danger" variant="flat" onPress={close}>
            取消
          </Button>
          <Button
            color="danger"
            isLoading={busy}
            onPress={async () => {
              if (!server) return;
              setBusy(true);
              setError("");
              const res = await deleteSharedLandingServer(server.id);

              setBusy(false);
              if (res.code !== 0) {
                setError(res.msg);
                toast.error(res.msg);

                return;
              }
              toast.success(`已删除「${server.name}」`);
              close();
              onDeleted();
            }}
          >
            删除服务器
          </Button>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
