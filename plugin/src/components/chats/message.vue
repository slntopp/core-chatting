<template>
  <render
    :settingsAvatar="true"
    messagePlacement="left"
    @contextmenu="show_dropdown"
  >
    <message-content
      :message="message"
      :attach-files="attachFiles"
      @click:file="onFileClick"
    />

    <!-- A poll rides along with the text: the message says what is being
         asked, the card is what you answer with. -->
    <message-poll v-if="message.poll" :message="message" />

    <div v-if="attachFiles?.length" class="chat__files">
      <div
        @click="() => onFileClick(file)"
        class="files__preview"
        :class="{ 'files__preview--image': file.type === 'image' }"
        v-for="file in attachFiles"
      >
        <n-tooltip trigger="hover">
          <template #trigger>
            <img
              v-if="file.type === 'image'"
              :src="file.url"
              :alt="file.name"
            />
            <img
              class="document-icon"
              v-else-if="file.type === 'document'"
              src="/icons/file.svg"
              :alt="file.name"
            />
          </template>
          {{ file.name }}
        </n-tooltip>
      </div>
    </div>
  </render>

  <Teleport to="body">
    <div
      v-if="currentImage.visible"
      class="chat-image-viewer"
      @click.self="currentImage.visible = false"
      @wheel.prevent="onViewerWheel"
    >
      <button
        class="chat-image-viewer__close"
        type="button"
        aria-label="Close"
        @click="currentImage.visible = false"
      >
        ×
      </button>
      <img
        ref="viewerImage"
        :class="{ 'is-zoomed': imageScale > 1 }"
        :alt="currentImage.alt"
        :src="currentImage.src"
        :style="{
          transform: `translate(${imagePan.x}px, ${imagePan.y}px) scale(${imageScale})`,
        }"
        @click="closeImageOnEmpty"
        @pointerdown="onImagePointerDown"
        @pointermove="onImagePointerMove"
        @pointerup="onImagePointerUp"
        @pointercancel="onImagePointerUp"
      />
      <div class="chat-image-viewer__bar">
        <div class="chat-image-viewer__who">
          <user-avatar round :size="36" :avatar="viewerSender" />
          <div>
            <div class="chat-image-viewer__name">{{ viewerSender }}</div>
            <div class="chat-image-viewer__time">{{ openedAt }}</div>
          </div>
        </div>
        <div class="chat-image-viewer__thumbs">
          <button
            v-for="file in gallery"
            :key="file.url"
            type="button"
            :class="{ 'is-on': file.url === currentImage.src }"
            @click="showImage(file)"
          >
            <img :src="file.url" :alt="file.name" />
          </button>
        </div>
        <div class="chat-image-viewer__tools">
          <button type="button" title="Zoom" @click="toggleImageZoom">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="10.5" cy="10.5" r="6.5" />
              <path d="M15.5 15.5 20 20" />
            </svg>
          </button>
          <button
            type="button"
            title="Download"
            @click="downloadFile(currentImage.alt, currentImage.src)"
          >
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M12 4v11" />
              <path d="m7 11 5 5 5-5" />
              <path d="M5 20h14" />
            </svg>
          </button>
        </div>
      </div>
    </div>
  </Teleport>

  <n-dropdown
    placement="bottom-start"
    trigger="manual"
    :x="x"
    :y="y"
    :show="show"
    :options="options"
    @clickoutside="show = false"
    @select="handle_select"
  />
</template>

<script setup lang="ts">
import {
  Component,
  computed,
  defineAsyncComponent,
  h,
  nextTick,
  onMounted,
  onUnmounted,
  reactive,
  watch,
  ref,
  toRefs,
} from "vue";
import {
  NButton,
  NDivider,
  NDropdown,
  NH2,
  NH3,
  NIcon,
  NSpace,
  NText,
  NTooltip,
  useThemeVars,
} from "naive-ui";
import messageContent from "./message/message_content.vue";
import messagePoll from "./message/message_poll.vue";

import { Chat, Kind, Message, Role, User } from "../../connect/cc/cc_pb";
import { useCcStore } from "../../store/chatting";
import { useAppStore } from "../../store/app";

import UserAvatar from "../ui/user_avatar.vue";
import UserItem from "../users/user_item.vue";
import { addToClipboard, getRelativeTime } from "../../functions.ts";
import { useDefaultsStore } from "../../store/defaults.ts";
import { storeToRefs } from "pinia";
import { useUsersStore } from "../../store/users.ts";

interface MessageProps {
  message: Message;
}

interface AttachFile {
  type: "image" | "document";
  name: string;
  url: string;
}

const CogIcon = defineAsyncComponent(
  () => import("@vicons/ionicons5/CogOutline")
);
const DownloadIcon = defineAsyncComponent(
  () => import("@vicons/ionicons5/DownloadOutline")
);
const ClipboardOutline = defineAsyncComponent(
  () => import("@vicons/ionicons5/ClipboardOutline")
);
const SparklesOutline = defineAsyncComponent(
  () => import("@vicons/ionicons5/SparklesOutline")
);
const PencilOutline = defineAsyncComponent(
  () => import("@vicons/ionicons5/PencilOutline")
);
const TrashOutline = defineAsyncComponent(
  () => import("@vicons/ionicons5/TrashOutline")
);
const EyeOutline = defineAsyncComponent(
  () => import("@vicons/ionicons5/EyeOutline")
);
const CopyOutline = defineAsyncComponent(
  () => import("@vicons/ionicons5/CopyOutline")
);
const ReviewOutline = defineAsyncComponent(
  () => import("../../assets/icons/ReviewOutline.svg")
);

const props = defineProps<MessageProps>();
const { message } = toRefs(props);

const emit = defineEmits(["approve", "convert", "edit", "delete"]);

const theme = useThemeVars();
const appStore = useAppStore();
const store = useCcStore();
const usersStore = useUsersStore();
const defaultsStore = useDefaultsStore();

const { admins } = storeToRefs(defaultsStore);
const { users } = storeToRefs(usersStore);

const sender = computed(
  () => users.value.get(message.value.sender)?.title ?? "Unknown"
);

// The copilot lane has its own kind now, so this is no longer guessed from
// "an admin note the bot happened to write" - an operator's own question to the
// assistant belongs to it just as much as the answer.
//
// Inside that lane the two speakers get different colours. Blue is the
// assistant; yellow is a human, the same yellow an admin note carries elsewhere,
// so "a person wrote this" reads the same everywhere in the plugin. Without the
// split both sides of the conversation looked alike and the pane read as one
// voice talking to itself.
const COPILOT_BOT_COLOR = "#4b8bf5";
const is_copilot = computed(() => message.value.kind == Kind.COPILOT);
const is_bot_sender = computed(
  () => !!users.value.get(message.value.sender)?.ccIsBot
);
// The accent for anything in an operator-only lane: the assistant's blue, or a
// human's yellow.
const lane_color = computed(() =>
  is_copilot.value && is_bot_sender.value
    ? COPILOT_BOT_COLOR
    : theme.value.warningColor
);

const x = ref(0);
const y = ref(0);
const target = ref<HTMLImageElement>();
const show = ref(false);
const options = computed(() => {
  let result = [];

  const label = (text: string) => () => h("b", {}, text);
  const icon = (component: any) => () =>
    h(NIcon, { size: 24, component: component });
  if (store.chats.get(message.value.chat!)?.role == Role.ADMIN) {
    result.push(
      {
        label: label(message.value.underReview ? "Approve" : "Review"),
        key: "approve",
        icon: icon(ReviewOutline),
      },
      {
        label: label(
          message.value.kind == Kind.ADMIN_ONLY
            ? "Convert to Message"
            : "Convert to Admin Note"
        ),
        key: "convert",
        icon: icon(ClipboardOutline),
      },
      {
        type: "divider",
        key: "d-pre-delete",
      }
    );
  }

  if (
    store.chats.get(message.value.chat!)?.role == Role.ADMIN ||
    message.value.sender == store.me.uuid
  ) {
    result.unshift(
      {
        label: label("Edit"),
        key: "edit",
        icon: icon(PencilOutline),
      },
      {
        type: "divider",
        key: "d-post-edit",
      }
    );
    result.push({
      label: label("Delete"),
      key: "delete",
      icon: icon(TrashOutline),
    });
  }

  if (target.value?.tagName.toLowerCase() === "img") {
    result.push({
      label: label("Download"),
      icon: icon(DownloadIcon),
      key: "download",
    });
  }

  result.push({
    label: label("Readers"),
    icon: icon(EyeOutline),
    key: "readers",
    children: message.value!.readers.map((r) => ({
      key: r,
      type: "render",
      render: () =>
        h(UserItem, { user: users.value.get(r) as User, actions: false }),
    })),
  });

  return result;
});

function handle_select(
  key: "approve" | "convert" | "edit" | "delete" | "download"
) {
  show.value = false;

  switch (key) {
    case "approve":
      emit("approve", message.value.underReview);
      break;
    case "convert":
      emit(
        "convert",
        message.value.kind == Kind.ADMIN_ONLY ? Kind.DEFAULT : Kind.ADMIN_ONLY
      );
      break;
    case "download":
      if (!target.value) return;
      downloadFile(
        target.value.alt,
        attachFiles.value.find((file) => target.value?.alt === file.name)
          ?.url || target.value.src
      );
      break;
    default:
      emit(key);
  }
}

function show_dropdown(e: MouseEvent) {
  e.preventDefault();
  show.value = false;

  nextTick(() => {
    show.value = true;
    target.value = e.target as HTMLImageElement;
    x.value = e.clientX;
    y.value = e.clientY;
  });
}

function avatar() {
  const elements = [
    h(UserAvatar, { round: true, size: 64, avatar: sender.value }),
  ];

  if (message.value.kind == Kind.ADMIN_ONLY || is_copilot.value) {
    elements.push(
      h(NIcon, {
        color: lane_color.value,
        size: 24,
        // Sparkles only where the assistant actually spoke: an operator asking it
        // a question is still a person, and marking them with the AI badge is how
        // the pane stopped showing who said what.
        component:
          is_copilot.value && is_bot_sender.value
            ? SparklesOutline
            : ClipboardOutline,
      })
    );
  }

  return h(
    NSpace,
    { vertical: true, justify: "start", align: "center" },
    () => elements
  );
}

const container_style = computed(() => {
  const is_sender = message.value.sender == store.me.uuid;
  const is_admin = admins.value.includes(message.value.sender);

  const paddingRight = appStore.isMobile ? "35px" : "45px";

  let style = {
    padding: "12px",
    borderRadius: theme.value.borderRadius,
    maxWidth: `calc(100% - ${paddingRight})`,
    border: `1px solid ${theme.value.borderColor}`,
    backgroundColor: is_sender
      ? "var(--n-color-hover)"
      : is_admin
      ? "color-mix(in hsl, var(--n-color-hover), white 10%)"
      : null,
  };

  if (message.value.underReview)
    style = {
      ...style,
      backgroundColor: theme.value.infoColor + "40",
      border: `1px solid ${theme.value.infoColor}`,
    };
  else if (is_copilot.value || message.value.kind == Kind.ADMIN_ONLY)
    style = {
      ...style,
      backgroundColor: lane_color.value + "40",
      border: `1px solid ${lane_color.value}`,
    };

  return style;
});

function fileUrl(url: string) {
  if (!url) return url;
  return /^https?:\/\//.test(url) ? url : `https://${url}`;
}

const attachFiles = computed<AttachFile[]>(() => {
  if (!message.value?.attachments) {
    return [];
  }

  const attachments: { url: string; title: string }[] =
    message.value?.attachments
      .map((uuid) => store.attachments.get(uuid))
      .filter((v) => !!v && v !== true);

  if (!attachments || !attachments.length) {
    return [];
  }

  const files: AttachFile[] = attachments?.map(({ url, title }) => {
    return {
      url: fileUrl(url),
      name: title,
      type: !!title.match(/\.(jpg|jpeg|png|gif|svg)$/i) ? "image" : "document",
    };
  });

  return files;
});

const now = ref(Date.now());
const interval = ref<number>();

onMounted(() => {
  interval.value = setInterval(() => (now.value = Date.now()), 1000);
});

onUnmounted(() => {
  clearInterval(interval.value);
});

function timestamp() {
  let result = "";
  if (message.value.edited) {
    result = "edited, ";
  }

  result += getRelativeTime(
    Number(message.value.edited ? message.value.edited : message.value.sent),
    now.value
  );

  let tooltip = [
    h(() => `Sent: ${new Date(Number(message.value.sent)).toLocaleString()}`),
  ];

  if (message.value.edited) {
    tooltip.push(
      h(NDivider, { style: { margin: "5px 0" } }),
      h(
        () =>
          `Edited: ${new Date(Number(message.value.edited)).toLocaleString()}`
      )
    );
  }

  return h(
    NTooltip,
    {
      placement: "top",
    },
    {
      trigger: () => h(NText, { depth: 3 }, () => result),
      default: () => tooltip,
    }
  );
}

function copyMessage() {
  let tooltip = [h(() => `Copy message`)];

  const copyIcon = () => h(NIcon, { size: 18, component: CopyOutline });

  return h(
    NTooltip,
    {
      placement: "right",
    },
    {
      trigger: () =>
        h(
          NButton,
          {
            circle: true,
            quaternary: true,
            onClick: () => addToClipboard(message.value.content),
          },
          () => copyIcon()
        ),
      default: () => tooltip,
    }
  );
}

const subStyle = computed(() =>
  window.top
    ? {
        decoration: "underline",
        cursor: "pointer",
      }
    : {
        decoration: "none",
        cursor: "default",
      }
);

interface RenderProps {
  messagePlacement?: "left" | "right" | "auto";
  settingsAvatar?: boolean;
}

function render(props: RenderProps, { slots }: any) {
  let is_sender: boolean;

  switch (props.messagePlacement) {
    case "left":
      is_sender = false;
      break;
    case "right":
      is_sender = true;
      break;
    case "auto":
    default:
      is_sender = message.value.sender === store.me.uuid;
  }
  let title = [
    h(appStore.isMobile ? NH3 : NH2, { style: "margin: 0" }, () =>
      h(
        NText,
        {
          class: "sub",
          style: "font-size: 16px; font-weight: 600; line-height: 1.3",
          onClick() {
            const uuid = message.value.sender;

            window.top?.postMessage(
              { type: "open-user", value: { uuid } },
              "*"
            );
          },
        },
        () => sender.value
      )
    ),
    h(
      NSpace,
      { wrapItem: false, wrap: false, align: "center", size: 4 },
      () => [timestamp(), copyMessage()]
    ),
  ];

  if (message.value.underReview) {
    title.push(
      h(
        NButton,
        {
          size: "small",
          type: "info",
          ghost: true,
          round: true,
          onClick: () => emit("approve", true),
        },
        () => "Approve"
      )
    );
  }

  if (is_sender) {
    title = title.reverse();
  }

  let elements = [
    props.settingsAvatar
      ? h(UserAvatar as Component, {
          id: "chat-message",
          style: {
            cursor: "pointer",
            marginTop: appStore.isMobile ? "4px" : undefined,
          },
          round: true,
          size: appStore.isMobile ? 26 : 50,
          iconSize: appStore.isMobile ? 21 : 28,
          onClick: (e: MouseEvent) => {
            let avatar = e.target as HTMLElement;

            if (avatar.id !== "chat-message") {
              avatar = avatar.closest("#chat-message") as HTMLElement;
            }
            const isOpen = JSON.parse(avatar.dataset.open ?? "false");

            if (show.value || isOpen) {
              show.value = false;
              delete avatar.dataset.open;
            } else {
              show_dropdown(e);
              avatar.dataset.open = "true";
            }
          },
          avatar: CogIcon,
        })
      : avatar(),
    h(NSpace, { align: "center", size: [12, 0] }, () => title),
    (slots as any).default(),
  ];

  if (is_sender) elements.reverse();

  return h(
    "div",
    {
      style: {
        display: "grid",
        gridTemplateColumns: is_sender ? "1fr auto" : "auto 1fr",
        gap: appStore.isMobile ? "0 10px" : "15px",
        ...container_style.value,
      },
    },
    elements
  );
}

const currentImage = reactive({ src: "", alt: "", visible: false });
const viewerImage = ref<HTMLImageElement | null>(null);
const imageScale = ref(1);
const imagePan = reactive({ x: 0, y: 0 });
const imageDrag = { active: false, moved: false, x: 0, y: 0 };

function resetImageZoom() {
  imageScale.value = 1;
  imagePan.x = 0;
  imagePan.y = 0;
}

function zoomAt(img: HTMLImageElement, nextScale: number, clientX: number, clientY: number) {
  const prev = imageScale.value || 1;
  const next = Math.min(4, Math.max(1, nextScale));
  if (next <= 1) {
    resetImageZoom();
    return;
  }
  const rect = img.getBoundingClientRect();
  const visualCenterX = rect.left + rect.width / 2;
  const visualCenterY = rect.top + rect.height / 2;
  const pointX = (clientX - visualCenterX) / prev;
  const pointY = (clientY - visualCenterY) / prev;
  const layoutCenterX = visualCenterX - imagePan.x;
  const layoutCenterY = visualCenterY - imagePan.y;
  const maxX = (img.offsetWidth * (next - 1)) / 2;
  const maxY = (img.offsetHeight * (next - 1)) / 2;
  imageScale.value = next;
  imagePan.x = Math.min(maxX, Math.max(-maxX, clientX - layoutCenterX - pointX * next));
  imagePan.y = Math.min(maxY, Math.max(-maxY, clientY - layoutCenterY - pointY * next));
}

function toggleImageZoom() {
  const img = viewerImage.value;
  if (!img || imageScale.value > 1) {
    resetImageZoom();
    return;
  }
  const rect = img.getBoundingClientRect();
  zoomAt(img, 2, rect.left + rect.width / 2, rect.top + rect.height / 2);
}

function onViewerWheel(event: WheelEvent) {
  const img = viewerImage.value;
  if (!img) return;
  const next = event.deltaY < 0 ? imageScale.value * 1.12 : imageScale.value / 1.12;
  zoomAt(img, next, event.clientX, event.clientY);
}

function onImagePointerDown(event: PointerEvent) {
  if (imageScale.value <= 1) return;
  imageDrag.active = true;
  imageDrag.moved = false;
  imageDrag.x = event.clientX - imagePan.x;
  imageDrag.y = event.clientY - imagePan.y;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

function onImagePointerMove(event: PointerEvent) {
  if (!imageDrag.active) return;
  const x = event.clientX - imageDrag.x;
  const y = event.clientY - imageDrag.y;
  if (Math.hypot(x - imagePan.x, y - imagePan.y) > 3) imageDrag.moved = true;
  const img = event.currentTarget as HTMLImageElement;
  const maxX = (img.offsetWidth * (imageScale.value - 1)) / 2;
  const maxY = (img.offsetHeight * (imageScale.value - 1)) / 2;
  imagePan.x = Math.min(maxX, Math.max(-maxX, x));
  imagePan.y = Math.min(maxY, Math.max(-maxY, y));
}

function onImagePointerUp() {
  imageDrag.active = false;
}

const gallery = computed(() => {
  const chat = store.currentChat;
  const list = chat
    ? store.chat_messages(chat as unknown as Chat)
    : [message.value];
  const files: (AttachFile & { sender: string; sent: number })[] = [];
  for (const item of list) {
    for (const uuid of item.attachments ?? []) {
      const attachment = store.attachments.get(uuid);
      if (!attachment || attachment === true) continue;
      const title = attachment.title || "";
      if (!/\.(jpe?g|png|gif|webp|svg)$/i.test(title)) continue;
      files.push({
        url: fileUrl(attachment.url),
        name: title,
        type: "image",
        sender: users.value.get(item.sender)?.title ?? "Unknown",
        sent: Number(item.sent),
      });
    }
  }
  if (files.length) return files;
  return attachFiles.value
    .filter((file) => file.type === "image")
    .map((file) => ({
      ...file,
      sender: sender.value,
      sent: Number(message.value.sent),
    }));
});

const shownImage = computed(
  () => gallery.value.find((file) => file.url === currentImage.src) ?? gallery.value[0]
);

const viewerSender = computed(() => shownImage.value?.sender ?? sender.value);

function formatSent(ts: number) {
  if (!ts) return "";
  const date = new Date(ts);
  const time = date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  const today = date.toDateString() === new Date().toDateString();
  return today ? `Сегодня, ${time}` : `${date.toLocaleDateString()}, ${time}`;
}

const openedAt = computed(() =>
  formatSent(shownImage.value?.sent ?? Number(message.value.sent))
);

function closeImageOnEmpty(event: MouseEvent) {
  if (imageDrag.moved) {
    imageDrag.moved = false;
    return;
  }
  const img = event.currentTarget as HTMLImageElement;
  const rect = img.getBoundingClientRect();
  const naturalWidth = img.naturalWidth;
  const naturalHeight = img.naturalHeight;
  if (!naturalWidth || !naturalHeight) {
    currentImage.visible = false;
    return;
  }
  const scale = Math.min(rect.width / naturalWidth, rect.height / naturalHeight);
  const drawnWidth = naturalWidth * scale;
  const drawnHeight = naturalHeight * scale;
  const left = rect.left + (rect.width - drawnWidth) / 2;
  const top = rect.top + (rect.height - drawnHeight) / 2;
  const inside =
    event.clientX >= left &&
    event.clientX <= left + drawnWidth &&
    event.clientY >= top &&
    event.clientY <= top + drawnHeight;
  if (!inside) currentImage.visible = false;
}

function showImage(file: AttachFile) {
  currentImage.src = file.url;
  currentImage.alt = file.name;
  resetImageZoom();
}

function stepImage(direction: 1 | -1) {
  const files = gallery.value;
  if (files.length < 2) return;
  const index = files.findIndex((file) => file.url === currentImage.src);
  const next = files[(index + direction + files.length) % files.length];
  showImage(next);
}

function onViewerKey(event: KeyboardEvent) {
  if (event.key === "Escape") currentImage.visible = false;
  if (event.key === "ArrowRight") {
    event.preventDefault();
    stepImage(1);
  }
  if (event.key === "ArrowLeft") {
    event.preventDefault();
    stepImage(-1);
  }
}

watch(
  () => currentImage.visible,
  (open) => {
    document.body.style.overflow = open ? "hidden" : "";
    if (open) window.addEventListener("keydown", onViewerKey);
    else window.removeEventListener("keydown", onViewerKey);
  }
);

onUnmounted(() => {
  document.body.style.overflow = "";
  window.removeEventListener("keydown", onViewerKey);
});

function onFileClick(file: AttachFile) {
  if (file.type === "image") {
    currentImage.src = file.url;
    currentImage.alt = file.name;
    resetImageZoom();
    currentImage.visible = true;
  } else {
    downloadFile(file.name, file.url);
  }
}

async function downloadFile(name: string, link: string) {
  const element = document.createElement("a");

  const response = await fetch(link);
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);

  element.setAttribute("href", url);
  element.setAttribute("download", name);
  element.click();
}
</script>

<style>
.n-space span img {
  max-width: 50vw;
}

.sub {
  cursor: v-bind("subStyle.cursor");
}

.sub:hover {
  text-decoration: v-bind("subStyle.decoration");
}

.chat__files {
  display: flex;
  justify-self: start;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  grid-column: 1 / 3;
  min-width: 0;
  max-width: 100%;
}

.chat__files .files__preview {
  display: flex;
  justify-content: center;
  align-items: center;
  width: 114px;
  height: 100px;
  padding: 5px;
  border-radius: 10px;
  overflow: hidden;
  cursor: pointer;
}

.chat__files .files__preview--image {
  width: auto;
  height: auto;
  max-width: 100%;
  padding: 0;
  overflow: visible;
  background: transparent;
}

.chat__files .files__preview > img {
  height: 100%;
  width: auto;
  max-width: 100%;
  object-fit: cover;
}

.chat__files .files__preview--image img {
  display: block;
  width: auto;
  height: auto;
  max-width: min(100%, 920px);
  max-height: 640px;
  object-fit: contain;
  border-radius: 8px;
}

.chat-image-viewer {
  position: fixed;
  inset: 0;
  z-index: 4000;
  display: flex;
  overflow: hidden;
  overscroll-behavior: contain;
  background: rgba(0, 0, 0, 0.88);
  padding: 16px 16px 108px;
  box-sizing: border-box;
}

.chat-image-viewer > img {
  display: block;
  width: auto;
  height: auto;
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 140px);
  margin: auto;
  flex-shrink: 0;
  object-fit: contain;
  transform-origin: center center;
  cursor: zoom-in;
  touch-action: none;
}

.chat-image-viewer > img.is-zoomed {
  cursor: grab;
}

.chat-image-viewer > img.is-zoomed:active {
  cursor: grabbing;
}

.chat-image-viewer__bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 4002;
  display: grid;
  grid-template-columns: minmax(160px, 1fr) auto minmax(120px, 1fr);
  align-items: center;
  gap: 16px;
  min-height: 84px;
  padding: 8px 16px 12px;
  background: linear-gradient(transparent, rgba(0, 0, 0, 0.82) 28%);
  color: #fff;
}

.chat-image-viewer__who {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.chat-image-viewer__name {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.2;
}

.chat-image-viewer__time {
  margin-top: 2px;
  color: rgba(255, 255, 255, 0.62);
  font-size: 12px;
}

.chat-image-viewer__thumbs {
  display: flex;
  gap: 8px;
  max-width: 46vw;
  overflow-x: auto;
}

.chat-image-viewer__thumbs button {
  flex: 0 0 auto;
  width: 46px;
  height: 62px;
  padding: 0;
  border: 2px solid transparent;
  border-radius: 6px;
  overflow: hidden;
  background: #111;
  cursor: pointer;
}

.chat-image-viewer__thumbs button.is-on {
  border-color: #fff;
}

.chat-image-viewer__thumbs img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.chat-image-viewer__tools {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

.chat-image-viewer__tools button {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: #fff;
  cursor: pointer;
}

.chat-image-viewer__tools button:hover {
  background: rgba(255, 255, 255, 0.12);
}

.chat-image-viewer__tools svg {
  width: 22px;
  height: 22px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.chat-image-viewer__close {
  position: fixed;
  top: 12px;
  right: 12px;
  z-index: 4001;
  width: 36px;
  height: 36px;
  border: 0;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.16);
  color: #fff;
  font-size: 26px;
  line-height: 1;
  cursor: pointer;
}

.chat__files .files__preview .document-icon {
  -webkit-filter: invert(0.75); /* safari 6.0 - 9.0 */
  filter: invert(0.75);
}
</style>
