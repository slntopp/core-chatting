<template>
  <div class="footer" @paste="handle_paste">
    <n-space
      v-if="chat?.role == Role.ADMIN"
      class="modes"
      style="grid-column: 1 / 3; gap: 5px"
      :wrap="!appStore.isMobile"
      :wrap-item="false"
    >
      <n-tooltip placement="top-start">
        <template #trigger>
          <n-button
            ghost
            size="small"
            :type="sendMode === 'admin' ? 'warning' : undefined"
            @click="sendMode = sendMode === 'admin' ? 'default' : 'admin'"
          >
            Notes
          </n-button>
        </template>
        Sent message as an Admin Note.
      </n-tooltip>

      <n-tooltip placement="top-start">
        <template #trigger>
          <n-button
            ghost
            size="small"
            :type="sendMode === 'approve' ? 'info' : undefined"
            @click="sendMode = sendMode === 'approve' ? 'default' : 'approve'"
          >
            Premoderate
          </n-button>
        </template>
        Message will be put under moderation, thus not visible to user until one
        of the Admins approves it.
      </n-tooltip>

      <n-tooltip placement="top-start">
        <template #trigger>
          <n-button
            ghost
            size="small"
            @click="handle_open_templates"
            :loading="isTemplatesLoading"
          >
            Templates
          </n-button>
        </template>
        Message templates created by our team. Ready to use.
      </n-tooltip>
    </n-space>

    <n-upload abstract v-model:file-list="fileList" list-type="image">
      <n-space class="textarea" vertical justify="center">
        <n-alert
          closable
          type="info"
          title="Editing"
          :style="appStore.isMobile ? 'width: 100%' : 'min-width: 50vw'"
          v-if="store.updating"
          @close="handle_stop_edit"
        />

        <n-tooltip placement="top-end">
          <template #trigger>
            <!-- :value="get_mention_value(store.current_message.content)" -->
            <!-- @update:value="set_mention_value($event)" -->
            <n-mention
              ref="input"
              size="small"
              type="textarea"
              style="width: 100%"
              placeholder="Type your message"
              v-model:value="store.current_message.content"
              :autosize="{
                minRows: appStore.isMobile ? 2 : 3,
                maxRows: appStore.isMobile ? 6 : 15,
              }"
              :options="mentionsOptions"
              :prefix="isMentionVisible ? '@' : ' @'"
              @input="onInput"
              @blur="check_mentioned"
              @keypress.prevent.enter.exact="handle_new_line"
              @keyup.prevent.ctrl.enter.exact="handle_send"
              @keyup.prevent.ctrl.shift.enter.exact="
                sendMode = 'admin';
                handle_send();
              "
              @keyup.prevent.ctrl.up.exact="handle_begin_edit"
            />
          </template>

          <ul v-if="!appStore.isMobile" style="padding: 0 0 0 10px">
            <li><kbd>Ctrl</kbd> + <kbd>Enter</kbd> to send message</li>
            <li v-if="chat?.role == Role.ADMIN">
              <kbd>Ctrl</kbd> + <kbd>Shift</kbd> + <kbd>Enter</kbd> to send
              message as Admin Note
            </li>
            <li><kbd>Ctrl</kbd> + <kbd>↑</kbd> to edit last message</li>
          </ul>
        </n-tooltip>
      </n-space>

      <n-space class="actions" style="flex-flow: nowrap">
        <n-upload-trigger abstract #="{ handleClick }">
          <n-button
            ghost
            circle
            :size="appStore.isMobile ? 'medium' : 'small'"
            type="info"
            @click="handleClick"
          >
            <template #icon>
              <n-icon :component="DownloadIcon" />
            </template>
          </n-button>
        </n-upload-trigger>

        <n-button
          ghost
          circle
          :size="appStore.isMobile ? 'medium' : 'small'"
          type="success"
          :color="(colorBySendMode as string)"
          @click="handle_send"
        >
          <template #icon>
            <n-icon :component="SendIcon" />
          </template>
        </n-button>
      </n-space>

      <n-upload-file-list v-if="fileList.length > 0" />
    </n-upload>

    <n-modal v-model:show="isTemplatesOpen">
      <n-card
        :style="
          appStore.isMobile
            ? 'width: 100vw; max-width: 100vw; min-height: 100dvh'
            : 'max-width: 60vw; width: 60vw; min-height: 80vh'
        "
      >
        <templates-view
          @select="handle_select_template"
          v-bind="templatesOptions"
        />
      </n-card>
    </n-modal>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref, watch } from "vue";
import {
  NAlert,
  NButton,
  NIcon,
  NMention,
  NSpace,
  NTooltip,
  NUpload,
  NUploadFileList,
  NUploadTrigger,
  NModal,
  NCard,
  MentionOption,
  UploadFileInfo,
} from "naive-ui";

import { useCcStore } from "../../../store/chatting";
import { Chat, Kind, Message, Role } from "../../../connect/cc/cc_pb";
import { useAppStore } from "../../../store/app";
import templatesView from "../../settings/templates.vue";
import { useDefaultsStore } from "../../../store/defaults";
import { storeToRefs } from "pinia";
import { useUsersStore } from "../../../store/users";

const SendIcon = defineAsyncComponent(
  () => import("@vicons/ionicons5/SendOutline")
);
const DownloadIcon = defineAsyncComponent(
  () => import("@vicons/ionicons5/DownloadOutline")
);

interface ChatFooterProps {
  chat: Chat;
  messages: Message[];
}
const props = defineProps<ChatFooterProps>();
const store = useCcStore();
const appStore = useAppStore();
const defaultsStore = useDefaultsStore();
const usersStore = useUsersStore();

const { admins, templates, metrics, departments, gateways } =
  storeToRefs(defaultsStore);
const { users, isUsersLoading } = storeToRefs(usersStore);

interface FileInfo extends UploadFileInfo {
  uuid?: string;
}

const input = ref();
const sendMode = ref("default");
const isMentionVisible = ref(false);
const fileList = ref<FileInfo[]>([]);

const templatesOptions = ref<any>(null);
const isTemplatesOpen = ref(false);
const isTemplatesLoading = ref(false);

const mentionsOptions = computed(() => {
  if (!props.chat || isUsersLoading.value) return [];
  const uuids = new Set([...props.chat.users, ...props.chat.admins]);
  const result: MentionOption[] = [];

  uuids.forEach((uuid) => {
    const { title } = users.value.get(uuid) ?? {};

    result.push({
      label: title ?? uuid,
      value: title?.replace(" ", "_") ?? uuid,
    });
  });

  return result;
});

const textareaColors = computed(() => {
  const color = colorBySendMode.value;

  return `
    --n-caret-color: ${color ?? "#63e2b7"};
    --n-color-focus: ${color ?? "#63e2b7"}1a;
    --n-border: 1px solid ${color};
    --n-border-hover: 1px solid ${color ?? "#63e2b7"};
    --n-border-focus: 1px solid ${color ?? "#63e2b7"};
  `;
});

const colorBySendMode = computed(() => {
  switch (sendMode.value) {
    case "admin":
      return "#f2c97d";
    case "approve":
      return "#70c0e8";
    default:
      return null;
  }
});

watch(textareaColors, async (value) => {
  await nextTick();
  const element = input.value?.$el.querySelector(".n-input");

  if (!element?.style) return;
  element.style.cssText += value;
});

watch(
  () => store.updating,
  (value) => {
    if (value) {
      const message = store.current_message;

      const attachments: { url: string; title: string; uuid: string }[] =
        message.attachments
          .map((uuid) =>
            store.attachments.has(uuid)
              ? { ...store.attachments.get(uuid), uuid }
              : null
          )
          .filter((v) => !!v && v !== true);
      if (!attachments || !attachments.length) {
        return;
      }

      attachments.forEach(({ uuid, title, url }) => {
        fileList.value.push({
          thumbnailUrl: `https://${url}`,
          name: title,
          uuid,
          id: uuid ?? "",
          status: "finished",
        });
      });
    } else {
      fileList.value = [];
    }
  }
);

let pasteCounter = 0;
// Paste an image straight from the clipboard: turn it into a pending upload in
// the same fileList the paperclip uses, so handle_send_files uploads it as usual.
function handle_paste(e: ClipboardEvent) {
  const items = e.clipboardData?.items;
  if (!items) return;
  let handled = false;
  for (const item of Array.from(items)) {
    if (item.kind !== "file" || !item.type.startsWith("image/")) continue;
    const file = item.getAsFile();
    if (!file) continue;
    handled = true;
    pasteCounter += 1;
    const ext = item.type.split("/")[1] || "png";
    const name =
      file.name && file.name !== "image.png"
        ? file.name
        : `pasted-${pasteCounter}.${ext}`;
    fileList.value.push({
      id: `paste-${pasteCounter}-${file.size}`,
      name,
      status: "pending",
      file,
      type: item.type,
      thumbnailUrl: URL.createObjectURL(file),
    } as FileInfo);
  }
  // Only swallow the paste when we actually captured an image; plain text pastes
  // must still land in the textarea.
  if (handled) e.preventDefault();
}

function onInput({ target }: { target: HTMLTextAreaElement }) {
  if (target.selectionStart !== target.selectionEnd) return;
  const symbol = target.value[target.selectionEnd - 1];
  const prevSymbol = target.value[target.selectionEnd - 2];

  if (symbol === "@" && prevSymbol === " ") {
    isMentionVisible.value = true;
  } else {
    isMentionVisible.value = false;
  }
}

function check_mentioned() {
  const existed = Array.from(users.value.values());
  const titles = store.current_message.content.match(/@[\w\d-]{1,}/g);

  store.current_message.mentioned = [];
  titles?.forEach((title) => {
    const { uuid } =
      existed.find(
        (user) => user.title.replace(" ", "_") === title.replace("@", "")
      ) ?? {};
    const mention = store.current_message.mentioned.includes(uuid ?? title);

    if (mention) return;
    store.current_message.mentioned.push(uuid ?? title);
  });
}

async function handle_send() {
  if (fileList.value.length > 0) {
    await handle_send_files();

    store.current_message.attachments = fileList.value.map(
      (f) => f.uuid
    ) as string[];
  }

  switch (sendMode.value) {
    case "admin":
      await store.handle_send(props.chat?.uuid ?? "", Kind.ADMIN_ONLY);
      break;
    case "approve":
      await store.handle_send(props.chat?.uuid ?? "", Kind.DEFAULT, true);
      break;
    default:
      await store.handle_send(props.chat?.uuid ?? "");
      break;
  }

  fileList.value = [];
}

async function handle_send_files() {
  for await (const file of fileList.value) {
    if (file.uuid) continue;
    const baseUrl = store.baseUrl.endsWith("/")
      ? store.baseUrl.slice(0, -1)
      : store.baseUrl;

    const response = await fetch(`${baseUrl}/attachments`, {
      method: "PUT",
      body: JSON.stringify({ title: file.name, chat: props.chat?.uuid }),
    });
    const { uuid, object_id: objectId } = await response.json();
    await fetch(objectId, { method: "PUT", body: file.file });

    const responseGet = await fetch(`${baseUrl}/attachments/${uuid}`);
    const { url } = await responseGet.json();

    file.url = `https://${url}`;
    file.uuid = uuid;
  }
}

function handle_begin_edit() {
  for (let i = props.messages.length - 1; i >= 0; i--) {
    const msg = props.messages[i];

    if (msg.sender == store.me.uuid) {
      store.updating = true;
      store.current_message = JSON.parse(JSON.stringify(msg));
      sendMode.value =
        msg.kind == Kind.ADMIN_ONLY
          ? "admin"
          : msg.underReview
            ? "approve"
            : "default";

      nextTick(() => {
        input.value?.focus();
      });
      break;
    }
  }
}

function handle_stop_edit() {
  store.updating = false;
  store.current_message = new Message({
    content: "",
  });
}

function handle_new_line() {
  const textarea = input.value.$el.querySelector("textarea");

  textarea.setRangeText(
    "\n",
    textarea.selectionStart,
    textarea.selectionEnd,
    "end"
  );
}

async function handle_open_templates() {
  isTemplatesLoading.value = true;
  try {
    if (templates.value.length === 0) {
      await defaultsStore.fetch_defaults(true);
    }

    if (!templatesOptions.value) {
      templatesOptions.value = {
        admins: admins.value,
        metrics: metrics.value,
        departments: departments.value,
        users: [...users.value.values()],
        templates: templates.value,
        gateways: gateways.value,
        isEdit: false,
      };
    }

    isTemplatesOpen.value = true;
  } finally {
    isTemplatesLoading.value = false;
  }
}

function handle_select_template(content: string) {
  store.current_message.content = content;
  isTemplatesOpen.value = false;
}

const deleteIconDisplayStyle = computed(() =>
  store.updating ? "none" : "flex"
);

defineExpose({ sendMode });
</script>

<style scoped lang="scss">
kbd {
  background-color: #eee;
  border-radius: 3px;
  border: 1px solid #b4b4b4;
  box-shadow: 0 1px 1px rgba(0, 0, 0, 0.2),
    0 2px 0 0 rgba(255, 255, 255, 0.7) inset;
  color: #333;
  display: inline-block;
  font-size: 0.85em;
  font-weight: 700;
  line-height: 1;
  padding: 2px 4px;
  white-space: nowrap;
}

textarea {
  overflow-wrap: anywhere;
}

.footer {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  width: calc(100% - 20px);
  gap: 5px 15px;

  .textarea {
    min-width: 100px;
    width: 100%;
  }

  .actions {
    justify-content: space-between;
  }

  :deep(
      .n-upload-file-list
        .n-upload-file
        .n-upload-file-info
        .n-upload-file-info__action
    ) {
    display: v-bind("deleteIconDisplayStyle");
  }

  @media (max-width: 900px) {
    width: 100%;
    box-sizing: border-box;
    padding: 4px 8px calc(8px + env(safe-area-inset-bottom));
    gap: 8px;

    .textarea {
      width: 100%;
    }

    .actions {
      display: flex;
      flex-direction: row !important;
      gap: 8px;
    }

    .modes {
      overflow-x: auto;
      flex-wrap: nowrap;
    }
  }
}
</style>
