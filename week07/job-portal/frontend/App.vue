<script setup>
import { ref, computed, onMounted } from "vue";
const user = ref(JSON.parse(sessionStorage.user || "null")),
  hr = computed(() => user.value?.role === "hr");
const email = ref(""),
  password = ref(""),
  register = ref(false),
  role = ref("student"),
  toast = ref("");
const tabs = computed(() =>
  hr.value ? ["岗位管理"] : ["发现岗位", "我的简历", "投递记录"],
);
const tab = ref(0),
  page = ref(1),
  rows = ref([]),
  resume = ref({}),
  form = ref({}),
  panel = ref(""),
  job = ref({}),
  detail = ref({}),
  ai = ref({}),
  inbox = ref([]),
  ip = ref(1),
  busy = ref(false);
const fields = {
  Name: "姓名",
  Contact: "联系方式",
  Education: "教育经历",
  Experience: "项目或实习经历",
  Skills: "技能",
};
const jobFields = {
  title: "岗位名称",
  company: "公司",
  location: "工作地点",
  description: "工作内容",
  requirements: "任职要求",
};
const sections = {
  highlights: "亮点",
  gaps: "差距",
  questions: "建议面试问题",
};
let timer, poll;
function notify(t) {
  toast.value = t;
  clearTimeout(timer);
  timer = setTimeout(() => (toast.value = ""), 3500);
}
function logout() {
  sessionStorage.removeItem("user");
  location.reload();
}
async function api(path, method = "GET", body) {
  const file = body instanceof FormData;
  const r = await fetch("/api/v1" + path, {
    method,
    headers: {
      Authorization: "Bearer " + (user.value?.token || "none"),
      ...(file ? {} : { "Content-Type": "application/json" }),
    },
    body: file ? body : JSON.stringify(body),
  });
  if (!r.ok) {
    if (r.status === 401 && user.value) logout();
    throw Error((await r.json()).message);
  }
  return r.headers.get("content-type").includes("event-stream")
    ? r
    : await r.json();
}
async function run(fn) {
  if (busy.value) return;
  busy.value = true;
  try {
    await fn();
  } catch (e) {
    notify(e.message);
  } finally {
    busy.value = false;
  }
}
async function login() {
  user.value = await api(
    "/auth/" + (register.value ? "register" : "login"),
    "POST",
    { email: email.value, password: password.value, role: role.value },
  );
  sessionStorage.user = JSON.stringify(user.value);
  password.value = "";
  await load();
}
async function load() {
  if (!user.value) return;
  if (tab.value === 1) {
    resume.value = await api("/student/resume");
    form.value = { ...(resume.value.draft || resume.value.current) };
  } else
    rows.value = (
      await api(
        (hr.value
          ? "/hr/jobs"
          : tab.value === 2
            ? "/student/applications"
            : "/jobs") +
          "?size=8&page=" +
          page.value,
      )
    ).items;
}
function navigate(i, p = 1) {
  if (busy.value) return;
  tab.value = i;
  page.value = p;
  rows.value = [];
  run(load);
}
onMounted(() => run(load));
async function upload(e) {
  const f = e.target.files[0];
  e.target.value = "";
  if (!f) return;
  const data = new FormData();
  data.append("file", f);
  await api("/student/resume/file", "POST", data);
  await load();
  notify("已生成草稿，请核对信息");
}
async function save() {
  await api("/student/resume", "PUT", form.value);
  await load();
  notify("简历已确认");
}
function show(mode, j = {}) {
  job.value = { ...j };
  panel.value = mode;
}
async function change(method) {
  const j = job.value;
  if (method === "DELETE" && !confirm("确认删除该岗位？")) return;
  if (method === "apply") {
    await api("/jobs/" + j.id + "/applications", "POST");
    notify("投递成功");
    panel.value = "";
    tab.value = 2;
    page.value = 1;
  } else {
    await api(
      "/hr/jobs" +
        (j.id ? "/" + j.id : "") +
        (method === "status" ? "/status" : ""),
      method === "status" ? "PATCH" : method,
      method === "status" ? { open: !j.open } : j,
    );
    panel.value = "";
    notify("已更新岗位");
  }
  await load();
}
const apps = computed(() => "/hr/jobs/" + job.value.id + "/applications");
async function candidates(j, p = 1) {
  job.value = j;
  ip.value = p;
  inbox.value = (await api(apps.value + "?size=8&page=" + p)).items;
  panel.value = "投递列表";
}
const analysis = computed(
  () => apps.value + "/" + detail.value.id + "/analysis",
);
async function readAI() {
  const path = analysis.value;
  const state = await api(path);
  if (panel.value !== "投递详情" || path !== analysis.value) return;
  ai.value = state;
  clearTimeout(poll);
  if (state.status === "running")
    poll = setTimeout(() => readAI().catch((e) => notify(e.message)), 2000);
}
async function inspect(a) {
  detail.value = await api(apps.value + "/" + a.id);
  ai.value = {};
  panel.value = "投递详情";
  await readAI();
}
async function analyze() {
  try {
    const r = await api(analysis.value, "POST");
    const reader = r.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = "";
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += value;
      const events = buffer.split("\n\n");
      buffer = events.pop();
      for (const event of events) {
        const [name, data] = event.split("\n");
        const value = JSON.parse(data.slice(6));
        ai.value = {
          status: name.slice(7),
          result: name === "event: result" ? value : null,
        };
        if (value.message) notify(value.message);
      }
    }
  } finally {
    await readAI();
  }
}
</script>
<template>
  <div v-if="toast" role="alert">{{ toast }}</div>
  <main v-if="!user" class="auth">
    <aside>
      <strong>◩　青程 · 校园招聘</strong>
      <h1>下一站，<br />去更远的地方。</h1>
    </aside>
    <form @submit.prevent="run(login)">
      <small>QINGCHENG　/　CAMPUS</small>
      <h2>{{ register ? "创建账号" : "欢迎回来" }}</h2>
      <p>{{ register ? "选择身份，开启校园招聘之旅" : "登录你的青程账号" }}</p>
      <div v-if="register" class="line">
        <button
          type="button"
          v-for="r in ['student', 'hr']"
          :class="{ light: role !== r }"
          @click="role = r"
        >
          {{ r === "hr" ? "企业 HR" : "学生" }}
        </button>
      </div>
      <label
        >邮箱<input
          v-model.trim="email"
          required
          type="email"
          placeholder="name@example.com"
      /></label>
      <label
        >密码<input
          v-model="password"
          type="password"
          required
          minlength="8"
          placeholder="至少 8 位"
      /></label>
      <button class="full" :disabled="busy">
        {{ register ? "注册并进入" : "登录" }}　→
      </button>
      <button class="link full" type="button" @click="register = !register">
        {{ register ? "已有账号？去登录" : "没有账号？立即注册" }}
      </button>
    </form>
  </main>
  <template v-else>
    <header>
      <strong>◩　青程</strong
      ><button
        v-for="(t, i) in tabs"
        :disabled="busy"
        :class="{ link: true, active: i === tab }"
        @click="navigate(i)"
      >
        {{ t }}</button
      ><button class="link end" @click="logout">退出</button>
    </header>
    <main class="desk">
      <section class="hero">
        <small>{{ hr ? "RECRUITING" : "CAMPUS" }}　 /　0{{ tab + 1 }}</small>
        <h2>{{ tabs[tab] }}</h2>
        <button v-if="hr" @click="show('新建岗位')">＋ 新建岗位</button>
      </section>
      <article v-if="tab === 1">
        <label class="drop"
          >{{ busy ? "处理中…" : "↑ 上传 PDF 或 DOCX · 最大 10 MiB"
          }}<input
            hidden
            type="file"
            accept=".docx,.pdf"
            :disabled="busy"
            @change="run(() => upload($event))"
        /></label>
        <details v-if="resume.current">
          <summary>查看当前正式简历 · #{{ resume.version }}</summary>
          <p v-for="(t, k) in fields">{{ t }}　{{ resume.current[k] }}</p>
        </details>
        <h3>{{ resume.draft ? "待确认草稿" : "编辑简历" }}</h3>
        <label v-for="(t, k) in fields"
          >{{ t
          }}<textarea
            v-model="form[k]"
            :rows="['Name', 'Contact'].includes(k) ? 1 : 3"
          />
        </label>
        <button @click="run(save)">确认并保存</button>
      </article>
      <template v-else>
        <article v-for="j in rows" class="line" :key="j.id">
          <b class="icon">{{ j.company.slice(0, 1) }}</b>
          <div>
            <h3>{{ j.title }}</h3>
            <p>
              {{ j.company }} ·
              {{
                tab === 2
                  ? new Date(j.created_at).toLocaleString("zh-CN")
                  : j.location || "地点待定"
              }}
            </p>
          </div>
          <em v-if="tab === 2" class="end">{{ j.status }}</em>
          <template v-else-if="hr">
            <em class="end">{{ j.open ? "招聘中" : "已下架" }}</em>
            <button class="light" @click="show('编辑岗位', j)">编辑</button>
            <button
              class="light"
              @click="
                job = j;
                run(() => change('status'));
              "
            >
              {{ j.open ? "下架" : "上架" }}
            </button>
            <button
              class="light"
              @click="
                job = j;
                run(() => change('DELETE'));
              "
            >
              删除
            </button>
            <button @click="run(() => candidates(j))">
              投递 · {{ j.count }}
            </button>
          </template>
          <button v-else class="end" @click="show('岗位详情', j)">
            查看详情 →
          </button>
        </article>
        <article v-if="!rows.length && !busy">暂无记录</article>
        <div class="line">
          <button v-if="page > 1" @click="navigate(tab, page - 1)">
            上一页</button
          ><button v-if="rows.length === 8" @click="navigate(tab, page + 1)">
            下一页
          </button>
        </div>
      </template>
    </main>
    <div v-if="panel" class="overlay">
      <article class="modal">
        <button class="light close" :disabled="busy" @click="panel = ''">
          关闭
        </button>
        <h2>{{ panel }}</h2>
        <template v-if="panel === '投递列表'">
          <p>{{ job.title }}</p>
          <p v-if="!inbox.length">暂未收到投递</p>
          <button
            v-for="a in inbox"
            class="light full"
            @click="run(() => inspect(a))"
          >
            {{ a.name }} · {{ new Date(a.created_at).toLocaleString() }} →
          </button>
          <button v-if="ip > 1" @click="run(() => candidates(job, ip - 1))">
            上一页
          </button>
          <button
            v-if="inbox.length === 8"
            @click="run(() => candidates(job, ip + 1))"
          >
            下一页
          </button>
        </template>
        <template v-else-if="panel === '投递详情'">
          <small>{{ job.title }}　/　简历快照 #{{ detail.version_id }}</small>
          <p v-for="(t, k) in fields">
            <b>{{ t }}</b
            >　{{ detail.profile[k] }}
          </p>
          <section v-if="ai.result" class="result">
            <h3>AI 匹配度 · {{ ai.result.score }} / 100</h3>
            <div v-for="(t, k) in sections">
              <b>{{ t }}</b>
              <p v-for="s in ai.result[k]">{{ s }}</p>
            </div>
          </section>
          <button
            v-else
            :disabled="busy || ai.status === 'running'"
            @click="run(analyze)"
          >
            {{
              {
                start: "准备中",
                running: "正在分析…",
                failed: "分析失败，点击重试",
              }[ai.status] || "AI 匹配分析"
            }}
          </button>
        </template>
        <template v-else-if="panel === '岗位详情'"
          ><div v-for="(t, k) in jobFields">
            <b>{{ t }}</b>
            <p>{{ job[k] || "待沟通" }}</p>
          </div>
          <button @click="run(() => change('apply'))">
            使用正式简历投递
          </button></template
        >
        <template v-else
          ><label v-for="(t, k) in jobFields"
            >{{ t
            }}<textarea
              :rows="['description', 'requirements'].includes(k) ? 3 : 1"
              v-model="job[k]"
            /></label
          ><button @click="run(() => change(job.id ? 'PATCH' : 'POST'))">
            保存岗位
          </button></template
        >
      </article>
    </div>
  </template>
</template>
