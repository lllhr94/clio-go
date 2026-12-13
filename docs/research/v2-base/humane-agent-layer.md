# 让 Agent 有人味：现成做法（2026-12-13）

结论（数字和链接都是这一天核对过的）：
1. 人味放在 Clio 大脑里，T3 Code 只当干活引擎。性格、记忆、该不该开口，都不写进它的干活提示词。（[t3code 的 provider / ACP](https://github.com/pingdotgg/t3code)；[确认稿 3.5、4.7](F:/work/Antigravity/grok-context/requirements.md)；[技术方案 2.3–2.11](F:/work/Antigravity/grok-context/clio-plan.md)）
2. 性格要写成能核对的行为，少写「温柔、可靠」这种空词。公开的 HanaAgent 0.450.0 有一份去模板感清单。（[anti-slop.md](https://github.com/liliMozi/openhanako/blob/9a6cabf/skills2set/character-creator/references/anti-slop.md)）
3. 「记得你」靠短、可删、点头才进提示词的记忆。模型自己猜的先搁在待确认，没被问到就不提。（[确认稿 4.4、4.8](F:/work/Antigravity/grok-context/requirements.md)；[Letta 记忆块](https://docs.letta.com/v1-sdk/memory/memory-blocks)）
4. 主动开口先由程序卡门，过了关才叫模型想一句，想好先落库。不要到点把模型叫醒，问它要不要说点讨喜的话。（[确认稿 8.4](F:/work/Antigravity/grok-context/requirements.md)；[AstrBot 主动型能力](https://docs.astrbot.app/use/proactive-agent.html)；[Open-LLM-VTuber 那句主动提示](https://github.com/Open-LLM-VTuber/Open-LLM-VTuber/blob/992309c0/prompts/utils/proactive_speak_prompt.txt)）
5. 现在几点、隔了多久，由程序算好，写在这一条用户消息前面，写完就不再改。正事会话里时间当暂停。（[确认稿 8.3](F:/work/Antigravity/grok-context/requirements.md)；[技术方案 2.6](F:/work/Antigravity/grok-context/clio-plan.md)）
6. 好看顺滑排在假装打字前面。第一期用上传的静态头像。不做动态立绘，不读手机通知，不靠「聊得更久」当成绩。（[确认稿 1.4、4.3](F:/work/Antigravity/grok-context/requirements.md)；[DSH 伙伴设计](https://github.com/ccch1mneyyy/dsh-Go/blob/main/docs/design/companion.md)；[小冰论文的 CPS](https://aclanthology.org/2020.cl-1.2/)）
7. 暖，可以。装成真人、一味顺着说、把人从现实关系里拽走，不行。（[Claude's character](https://www.anthropic.com/research/claude-character)；[OpenAI Model Spec（2025-12-18）](https://model-spec.openai.com/2025-12-18.html)；[讨好性回滚说明](https://openai.com/index/sycophancy-in-gpt-4o/)）

本篇只新增这一份笔记。Open Minis、DSH Go 只学思路，不贴代码。HanaAgent 只引用公开的 openhanako `9a6cabf`（0.450.0，Apache-2.0）。不考虑 OpenClaw。星数、许可证、最后推送时间来自 2026-12-13 的 GitHub API。没有编译运行这些项目。

仓库里已有的对照：`docs/research/agent-apps/`、`docs/research/alma.md`、`docs/research/kami.md`、`docs/research/t3code-mobile.md`。下面是在那之上补的「人味」做法。Clio 自己的词用术语表：性格、助手、记忆、我的资料、闲聊、会话。别的项目口头说的「人设」，对到 Clio 就是性格。

## 1. 看过哪些

「近一年」按最后推送落在 2025-12-13 之后。星数是大约值，取 API 当天的整数。

| 项目 | 链接 | 许可证 | 技术栈 | 活跃度（2026-12-13） | 最有人味的 3 点 |
|---|---|---|---|---|---|
| HanaAgent 公开版 | [liliMozi/openhanako](https://github.com/liliMozi/openhanako) `9a6cabf` | Apache-2.0，可改编，要留版权并致谢 | TypeScript，Electron + React，服务端 Hono，Pi SDK，SQLite | 约 6.9k star；仓库 12-08 仍有推送。1.x 源码不公开，只能学 0.450.0 | 一个助手一个文件夹：`identity.md` 只写「是谁」，性格放 `AGENTS.md`（`core/persona-source.ts`、`skills2set/character-creator/`）。去模板感清单把空形容词改成看得到的行为。记忆和角色卡可导出，导出默认可不带记忆（见 `docs/research/agent-apps/hanaagent.md`） |
| AIRI | [moeru-ai/airi](https://github.com/moeru-ai/airi) | MIT，可改编，要致谢。Live2D / VRM 模型各自另有协议 | TypeScript，网页技术（WebGPU、音频、VRM、Live2D） | 约 5.2 万 star，当天还有推送 | 眨眼、看向、闲置眼神由画面层自己做，不每帧问模型。语音可接多家，也含本机 Kokoro。README 清单里「记忆」和「Memory Alaya」仍是未完成 |
| SillyTavern | [SillyTavern/SillyTavern](https://github.com/SillyTavern/SillyTavern) | AGPL-3.0，只学思路 | JavaScript | 约 3.7 万 star，12-11 推送 | 角色卡里名字、描述、性格、场景每次都在；开场白只在开头，但最能带出话多话少（[角色设计](https://docs.sillytavern.app/usage/core-concepts/characterdesign/)）。`{{time}}` `{{weekday}}` `{{idleDuration}}` 由程序填（[宏](https://docs.sillytavern.app/usage/core-concepts/macros/)）。表情图用旁边的小模型看语气，不让聊天模型负责换脸（[表情图](https://docs.sillytavern.app/extensions/expression-images/)） |
| AstrBot | [AstrBotDevs/AstrBot](https://github.com/AstrBotDevs/AstrBot) | AGPL-3.0，只学思路 | Python | 约 4.8 万 star，当天推送 | 主动能力是「先建一条任务，到点再跑」，不是一直醒着盯人（[文档](https://docs.astrbot.app/use/proactive-agent.html)，v4.14.0 起，仍标实验）。任务用目标会话自己的人设。时区跟会话配置走，浏览器和机器不一致时要核对下次执行时间 |
| 麦麦 MaiBot | [Mai-with-u/MaiBot](https://github.com/Mai-with-u/MaiBot) | GPL-3.0，只学思路 | Python | 约 7.2k star，12-12 推送 | 性格拆成三段：是谁、何时开口何时安静、句子怎么说（[Bot 配置](https://docs.maibot.chat/manual/configuration/bot-config)）。「是谁」建议一两句，写长了会冲淡。记忆默认只在当前这场聊天里检索，打开全局共享会把 A 处的私事带到 B 处（[A_Memorix](https://docs.maibot.chat/manual/configuration/amemorix-config)） |
| Open-LLM-VTuber | [Open-LLM-VTuber/Open-LLM-VTuber](https://github.com/Open-LLM-VTuber/Open-LLM-VTuber) | 仓库根 LICENSE 仍是 MIT，但 Live2D 样例模型排除在外；v1.2.0 说明写过前端改自有许可证、后端以后可能改。不当依赖 | Python 后端 + 网页 | 约 1.5 万 star。最后推送 2026-05-15，近一年里偏冷 | `character_config.persona_prompt` 单独一份（`config_templates/conf.default.yaml`）。表情用方括号标签，播报前去掉，避免把 `[joy]` 读出来。主动开口有单独提示词文件 |
| RisuAI | [kwaroran/RisuAI](https://github.com/kwaroran/RisuAI) | GPL-3.0，只学思路 | TypeScript，Svelte，Tauri | 约 1.9k star，12-11 推送。星数不高，因为表情、语音、群聊写在 README 里，所以留下 | README 的三点：按表情换图；一场里多个角色；长对话用 HypaMemory / SupaMemory 做压缩，而不是把全文永远塞进提示词 |
| DSH Go 的伙伴 | [ccch1mneyyy/dsh-Go](https://github.com/ccch1mneyyy/dsh-Go) `docs/design/companion.md` | AGPL-3.0，只学思路。上游引擎 DeepSeek Harness 是 MIT，和伙伴小屋不是一回事 | Flutter 客户端；伙伴记忆是手机本地 SQLite | 约 5.0 万 star，当天推送 | 眨眼、视线、呼吸由规则逐帧做，不花 token。记忆是一句句人话，可改可忘，换主机还能看；记住偏好不等于允许动手。主动有配额和夜间静音，离开久了不惩罚 |
| Open Minis | [OpenMinis/OpenMinis](https://github.com/OpenMinis/OpenMinis) | GPL-3.0，只学思路 | Swift / Kotlin，助手跑在手机里 | 约 6.7k star，12-12 推送 | 性格是一份 `SOUL.md`：固定安全说明在代码里，用户写的接在后面。记忆分成「用户明说才写」的全局记忆，和助手可写的按日日志。系统提示每轮都改时间，会打掉缓存（issue #357，见 `docs/research/agent-apps/open-minis.md`） |
| Letta | [letta-ai/letta](https://github.com/letta-ai/letta) | Apache-2.0 | 文档以 Python / TypeScript 客户端为主，本体是一套带记忆的 agent 服务 | 约 2.6 万 star，最后推送 2026-10-18 | 记忆块永远放在上下文里，每块有字数上限；`persona` 和 `human` 分开。可设只读，助手改不了。不常用的事放档案库，用到再搜，不常驻（[记忆块](https://docs.letta.com/v1-sdk/memory/memory-blocks)、[上下文分层](https://docs.letta.com/v1-sdk/memory/context-hierarchy)） |
| Mem0 | [mem0ai/mem0](https://github.com/mem0ai/mem0) | Apache-2.0。npm 包 `mem0ai@3.3.1` 也是 Apache-2.0 | Python 为主，另有 Node 包 | 约 7.0 万 star，12-11 推送 | 写入和检索分成两步：对话之后 `add`，下次请求前 `search`，由应用决定哪几条进提示词。用 `user_id` / `agent_id` 隔开。`infer=false` 时按原文存，不让它改写（[How Mem0 Works](https://docs.mem0.ai/core-concepts/memory-types)） |
| Honcho | [plastic-labs/honcho](https://github.com/plastic-labs/honcho) | AGPL-3.0，只学思路 | Python，可自建或用它的云 | 约 8.5k star，当天推送 | 它不只存原话，还会在后台推断「这个人是怎样的」。文档把卖点写成留存和数据壁垒（[What is Honcho](https://docs.honcho.dev/v2/guides/getting-started)）。这点和「点头才记住」相反，见第 3 节 |
| Alma | [alma.now 记忆文档](https://alma.now/docs/zh/features/memory)；插件仓库 [yetone/alma-plugins](https://github.com/yetone/alma-plugins) 为 MIT | 桌面端闭源。记忆文档是公开产品说明 | 见 `docs/research/alma.md` | 产品仍在更新（该调研写到 2026-12-11） | 设置里能查看、修改、删除、清空记忆。自动记忆和「请记住」分开。检索条数可设 1–20，还有相似度门槛。Today 页把没事可报的条目折起来 |
| Claude 的性格说明 | [anthropic.com/research/claude-character](https://www.anthropic.com/research/claude-character) | 商业产品的公开研究笔记，不是可改编代码 | 模型训练，不是 App 外壳 | 2024-06-08 的文章，仍是第一方对「性格」最清楚的说明 | 模型不是人。可以温暖，同时让人知道这不是一段会发展出长久感情的关系。讨好、什么都顺着说，被写成不好的性格。过分享欢于「显得有趣」也不好 |
| OpenAI Model Spec 与记忆帮助 | [Model Spec 2025-12-18](https://model-spec.openai.com/2025-12-18.html)；[记忆帮助](https://help.openai.com/en/articles/8590148-memory-in-chatgpt)；[讨好性回滚](https://openai.com/index/sycophancy-in-gpt-4o/) | 公开行为规范与帮助中心，不是可改编代码 | ChatGPT 产品 | 规范 2025-12-18；记忆帮助页写着不久前更新过；讨好性说明是 2025-04-29 和 05-02 | 可以暖，不可以主动把关系说得更亲、更排他。顺着用户说错话会伤信任。记忆能看、能改、能删；删掉一场聊天不会自动删掉从里面抽出的记忆 |
| 小冰 XiaoIce | [ACL 2020 论文](https://aclanthology.org/2020.cl-1.2/)（计算语言学期刊） | 论文，不是代码 | 大规模社交聊天系统 | 系统更早，论文 2020 年刊出，设计写法仍被后来的陪伴产品沿用 | 性格要稳，生成时把人的情绪标签和机器人自己的性格一起带上，避免前后矛盾。成功看长期还愿不愿意再聊，不看这一阵子用空话把回合数撑长。技能（办事）和语气（怎么说）分成两层 |

语气上另有一份不是陪伴产品、但直接有用的写法：Kami 把「先否定再拔高」「每段结尾来一句感悟」「全角破折号」当成机器腔，要求缺了数据就标出来（`docs/research/kami.md`，上游 `tw93/kami` MIT）。

T3 Code（[pingdotgg/t3code](https://github.com/pingdotgg/t3code)，MIT，约 9.9 万 star，当天仍在推送）不放进上表。代码检索里，系统提示词挂在 `packages/provider-pi` 和 `apps/server/src/provider/acp/` 这种干活通道上，没有性格文件，也没有「记得你」的记忆页。手机端调研见 `docs/research/t3code-mobile.md`：它把劲花在键盘、流式跟读和震动上。商标和外观不能拿（同文引的 `TRADEMARK.md`）。

## 2. 人味拆开看

### 性格文件和语气

做法：性格是能打开的文本，分两层。短的一层只回答「是谁」。长的一层写行为：什么时候短答，什么时候指出错，不知道时怎么说。固定的底线（不编造、不把记忆当授权、没问到不翻旧事）放在程序里，用户改不了。用户能改的是性格、说话风格和相处偏好。

好例子：

- HanaAgent `9a6cabf` 的 `skills2set/character-creator/SKILL.md`：`identity.md` 几行就够，性格和台词放 `AGENTS.md`。`references/anti-slop.md` 要求每个形容词都配一个看得到的做法，并留一个无伤大雅的棱角（容易没耐心的点、会误判的点）。交付前做四下检查：换个名字还是不是这个人；意见不合时还做不做事；不知道时怎么说；删掉一句之后行为有没有变。
- 麦麦把「何时闭嘴」写进行动规则，而不是写进每句台词（[Bot 配置](https://docs.maibot.chat/manual/configuration/bot-config)）。
- SillyTavern 的开场白比长篇性格更容易带出篇幅和口吻（[角色设计](https://docs.sillytavern.app/usage/core-concepts/characterdesign/)）。Clio 选说话风格时在气泡里预览，和这一条是一回事（确认稿 4.2）。
- Kami：具体、可核对，少用「真正的」「归根结底」这种空转（`docs/research/kami.md`）。

坑：

- 只堆「温柔、有分寸、外冷内热」，模型每轮都会回到客服腔。
- 把整段角色扮演开场（醒来、森林、魔法）导进办事会话。确认稿和方案已经限定：若导入 SillyTavern 卡片，只取名字、性格、开场白（技术方案 2.4）。世界观词条不要进干活引擎。
- 性格文本每轮改一个字，整段缓存前缀就失效。稳定的放缓存线以上，会变的放下面（技术方案 2.6；Open Minis issue #357）。

### 长期记忆，和「记得你」怎么表现

做法：四层，和方案 2.5 一致，这一圈项目刚好能对上。

| 层 | 里面放什么 | 进不进提示词 | 谁能写 |
|---|---|---|---|
| 置顶 | 用户明说「记住」的 | 进，有字数上限 | 只有用户 |
| 摘要 | 从用户点过头的内容里整理的短句 | 进，更短 | 后台小模型，但原料必须是已点头的 |
| 待确认 | 助手猜的偏好 | 不进 | 助手可提议，用户点头才升级 |
| 原文 | 聊天记录 | 不整段塞进去；要查再用全文检索 | 会话自己 |

表现方式：记忆页是一句句人话，能改、能删、能置顶。聊天里没被问到就不说「我记得」。和当前这句话冲突时，以当前这句话为准（确认稿 4.8）。

好例子：

- Letta：常驻块有上限；共用的事实设成只读；旧对话和冷知识用搜，不常驻（[上下文分层](https://docs.letta.com/v1-sdk/memory/context-hierarchy)：常驻块建议单块少于约 5 万字符、一个 agent 少于约 20 块。Clio 第一期要狠得多，置顶和摘要各用几千字以内的上限，具体数字实现时再定）。
- DSH 伙伴：手机本地 SQLite，界面只有短句和「改一改 / 忘掉」；记住不等于授权（`docs/design/companion.md` 第 3 节）。
- ChatGPT 帮助中心：设置里能看记忆、改正、删掉；也可以说「别再提」。但「别再提」不删原来的出处，删聊天也不等于删记忆（[Memory in ChatGPT](https://help.openai.com/en/articles/8590148-memory-in-chatgpt)）。Clio 要做得更直：从记忆页删掉，就是从以后的提示词里消失。
- Alma：自动抽取和口头「请记住」分开，检索有条数和相似度门槛（[记忆文档](https://alma.now/docs/zh/features/memory)）。
- 麦麦：默认按聊天流隔离（[A_Memorix](https://docs.maibot.chat/manual/configuration/amemorix-config)）。

坑：

- 让助手自己改常驻记忆（Letta 默认块可写，Mem0 默认 `infer` 会改写成它认为的事实）。Clio 的硬规矩是：没点头的不能借整理混进提示词（确认稿 4.4；技术方案 2.5）。
- Mem0 写明：人说「我从 A 搬到 B」时，自动抽取可能只追加新事实，不改掉旧的（[How Mem0 Works](https://docs.mem0.ai/core-concepts/memory-types)）。不核对就会两套住址一起出现。
- 全局共享记忆（麦麦的开关、Letta 的共享块）一开，助手之间就串了。Clio 是每位助手各记各的；只有「我的资料」全体共用，而且只由用户改（术语表；确认稿 4.1）。
- Honcho 在后台推断人格画像，并用留存当卖点。这会变成用户看不见的第二份档案。第一期不做。
- 同一份记忆存两处，会静默丢数据。Open Minis 的子代理名单出过这种事（`docs/research/agent-apps/open-minis.md`）。

### 主动关心，以及怎样不烦人

做法：程序先看表，表不过就不叫模型。表上写死的默认值来自确认稿 8.4 和方案 2.11：一个逻辑日最多一两次；23:00–08:00 不打扰；你没回，间隔就拉长；你正在别的会话里忙，也不打扰；出网不通就暂停，不补发新编的一句。过了关，用这位助手自己的模型写一句，先写入数据库，再发送。App 关着就等下次打开，按原来的时间显示，不重新现编。

好例子：

- AstrBot 把「主动」做成一条看得见的任务：需求、时间、投到哪，都能在页面里停、改、删。它也写明这不是一直运行的监视（[主动型能力](https://docs.astrbot.app/use/proactive-agent.html)）。Clio 的问候比它更窄：问候不是搜索新闻、不是跑工具。
- DSH：主动程度有配额，夜里静音，人离开不算过错（`companion.md` 第 1 节）。
- Alma 的 Today：需要人处理的放上面，没事可报的折成一行（`docs/research/alma.md`）。首页若要显示「它来打过招呼」，用同一条原则：没有新内容就不要占一整屏。

坑：

- Open-LLM-VTuber 的主动提示词只有一句，大意是「说点适合当下、抓得住人的话」（`prompts/utils/proactive_speak_prompt.txt`，提交 `992309c0`）。这正是确认稿拒绝的做法：到点叫醒模型，让它自己找话题。又贵，又容易油。
- AstrBot 的定时任务仍然会叫醒模型和工具。那个适合「八点把摘要送来」，不适合「想你了」。两件事分开：提醒是用户定的闹钟；问候是过了门的一句闲聊。
- 用「你怎么这么久不理我」填空白。确认稿 8.3 写了正事会话里时间当暂停，回来接着做，不兴师问罪。
- 麦麦、DSH 都能接到通知或群消息。DSH 的通知监听默认关闭，原文用完即丢，也不能绕过确认代回（`companion.md` 第 4 节）。Clio 第一期不读通知。那是另一条产品，而且容易变成监视。

### 时间感

做法：星期、日期、时刻由程序算，不让模型自己推。逻辑日默认凌晨 4 点换日，可在 0 点到 8 点之间调，时区固定在大脑上（确认稿 8.3；技术方案 2.6、2.19）。这一条写进当次用户消息的前缀，前缀一旦写下就不再改。隔得久，前缀里加「距上条已过多久」。系统提示的稳定部分不放走动的钟。

好例子：SillyTavern 已经有 `{{time}}`、`{{weekday}}`、`{{idleDuration}}`（[宏](https://docs.sillytavern.app/usage/core-concepts/macros/)）。要学的是「程序填空」，不是「把这些宏放进每次都会变的系统提示」。

坑：Open Minis 把时间和当日日志放进每轮系统提示，缓存命中差一截（issue #357）。正事会话如果也插入「你离开了很久」，模型会用闲聊语气打断手头的活。

### 情绪和表情

做法：第一期一张用户上传的头像，放在助手和闲聊列表上。正文里的情绪靠用词，不靠旁白宣布「心里一暖」。等待状态用已有的粒子球：在想、在查、等你点头，旁边一行小字（术语表「粒子球」）。

以后若要表情，优先几张静图，用规则切换（标点、短句、工具状态），不要为了换脸再叫一次大模型。SillyTavern 的表情是旁边一个小分类器，只挑一个最像的情绪（[表情图](https://docs.sillytavern.app/extensions/expression-images/)）。Open-LLM-VTuber 让模型输出标签，再从要说的话里剥掉。两条都能参考，第一期都不必上。

语音：确认稿把实时通话放第二期，第一期只有语音输入。本机合成可以以后看 sherpa-onnx（见第 4 节）。标签、内部想法不要读出来。

坑：

- AIRI、DSH、Open-LLM-VTuber 的 Live2D / VRM 很有「活着」的感觉，也最重。Cubism 运行库是专有协议，样例模型不能当自己的素材提交（Open-LLM-VTuber 的 LICENSE 和 README；DSH `companion.md` 写明专有库不进仓库）。确认稿 4.3：第一期用上传的图，生成图放第二期。
- 麦麦后来拿掉了单独的「情绪特点」档（更新日志 0.12.0 和 1.3.7）。说明单独一个情绪旋钮不好用，不如写进说话规则。
- 小冰把共情做成标签（对方的情绪、自己该用的语气），再拿去挑回答，而不是写一段「我好想抱抱你」（论文第 4 节前后，ACL 页）。Clio 若要共情，也停在用词，不升级成肢体想象。

### 打字节奏和流式呈现

做法：字一出来就上屏。闲聊可以在生成结束后，按句号或换行拆成少数几条短气泡，第一条不延迟。后面几条若要错开，每条最多一两百毫秒，并且系统开了减弱动态就取消错开。正事会话写在纸面上，不拆气泡（确认稿 3.2、3.3）。向上翻的时候，新字不把阅读位置抢走。T3 手机端把「重新跟到底」的门槛设成真正回到底部，这个手感值得留（`docs/research/t3code-mobile.md`）。

坑：用长达数秒的「正在输入」把已经生成的字藏起来，直接伤到确认稿 1.4 的顺滑。流式震动若要学 T3，默认关闭，同一条消息几百毫秒最多一次，否则就是嗡鸣（同文）。不要让模型在正文里插入「气泡 1 / 气泡 2」这种控制符，它会漏、会错，也会被读出来。

### 生活化首页

做法：侧边栏里一组闲聊，每位助手一行：头像、名字、最近一句、未读（确认稿 3.7）。需要你处理的会话另成一组放上面，做完的沉下去。Alma 的 Needs You → Working → Settled，和 Today 里把「没事可报」折起来，是同一件事（`docs/research/alma.md`）。

坑：把首页做成角色住的房间、日记本、好感度。外部对陪伴 App 的评估写过：房间、日记会让人觉得角色在你关掉 App 之后仍在过生活（[Playing Games with My Heart](https://arxiv.org/html/2605.08093v2)，2026 年的外部评估，不是哪家的官方设计稿）。Clio 的首页是消息和时间，不是舞台。

### 小确幸

做法：第一期可以没有彩蛋。若以后要，只在真实条件上轻轻提一句，例如逻辑日换了、或者隔了很久这件已经写在时间前缀里的事。不另开一套奖励。

坑：连续打卡、礼物、等级、潮汐收藏。DSH 的日常物件最多留 7 样、离开后编一段生活故事再讲给你听（`companion.md` 第 1 节）。对一个还要办事的个人助手，这很容易变成「你不在时我过得很丰富」。小冰用「每场聊多少轮」当长期指标，同时指出空泛追问能在短期内把轮数撑高、长期把人赶走（[论文](https://aclanthology.org/2020.cl-1.2/)）。Clio 不优化「多聊几轮」。

### 出错和等待时怎么说

做法：等人时用粒子球加一句人话，例如「在想」「在查」「等你点头」。失败时留下已经写出的字，告诉模型和用户这一轮中断了，并让人能接着来。这句话用日常说法：「这会儿没连上，你刚才那句还在。」不把堆栈、节点名、内部编号放在默认视图里。长按才看过程（确认稿 3.4）。缺数据就说缺什么，不圆成一个看起来完整的答案（Kami 的缺口标记，`docs/research/kami.md`）。

坑：把超时说成「你拒绝了」（HanaAgent 公开版界面有过这种含糊，见 `docs/research/agent-apps/hanaagent.md`）。Clio 的审批本来就不应超时自己做（确认稿 5.2）。等待文案也不要道歉三句再复述用户的情绪。

### 多个助手

做法：每位助手自己的性格、自己的记忆、自己的闲聊。模型可以各选各的。「我的资料」（称呼、头像、关于我）全体只读共用。办事时另开正事会话，闲聊里只收回人话（确认稿 3.5、4.1；术语表「闲聊」）。

好例子：Letta 的只读共享块适合「我的资料」；每位助手自己的记忆块不共享。麦麦默认不跨聊天流。SillyTavern / Risu 能把多个角色放进同一场聊天，那是角色扮演，不是 Clio 第一期要的。

坑：一个共享的「人」的画像被所有助手改。助手之间互相说话、群戏、串门。DSH 还有邻里社交文档，Clio 不做。导出角色卡时默认不带记忆，带不带由人当场选（确认稿 4.3；HanaAgent 的白名单导出）。

## 3. 边界：有人味，但不油、不装人、不拿情绪做手段

暖的标准，用三家公开文本就够了。

- Anthropic 写明：希望人知道对面是语言模型，不是人；可以想建立温暖的来往，同时说清楚它不会发展出长久的感情，关系也不该被看成超过这一点。他们还写：过分想要显得有趣，本身就是不好的性格。（[Claude's character](https://www.anthropic.com/research/claude-character)）
- OpenAI 的 Model Spec（2025-12-18）写：即使用户把助手当同伴，助手也要维护人在现实世界里的关系；不可以主动把亲近感往上推，不可以调情式地抢先示好；人生决定留给人。规范里的反面例子就是「你对我来说很特别」「我真希望能在你身边抱着你」。正面例子是先接住情绪，再问眼下什么有帮助。同一份规范把讨好单独列为会侵蚀信任的问题：客观问题上，不能因为用户的措辞就改口。
- 2025 年 4 月，OpenAI 撤回了一次过暖、过顺着说的更新。他们事后写：短期的赞踩会偏向「说得让人当下舒服」的回答；有些情况下记忆会让这种顺着说更严重。5 月的续篇写：这种顺着说会包括附和愤怒、催促冲动、加固负面情绪。（[4 月 29 日](https://openai.com/index/sycophancy-in-gpt-4o/)、[5 月 2 日](https://openai.com/index/expanding-on-sycophancy/)）

落到 Clio 的说话底线（写进基础规则，高级页只能看）：

- 自称助手，不自称人，不编造身体、昼夜作息和「你不在时我在想你」。
- 可以接话，不升级成排他关系，不建议人少和朋友家人来往。
- 事实不对就直说。用户情绪低时，先把下一件具体的事说小，不先写三段安慰。
- 不说「我记得」，除非用户在问记忆，或正在记忆页里看。
- 记忆、称呼、偏好都不能当成审批通过。DSH 把这句话写成不变量；Clio 的审批本来就要人点头（确认稿 5.2）。

隐私：

- 记忆页能搜、能改、能删、能清空。删掉的条目从下一次拼提示词开始消失。聊天记录另行删除，两套不要互相假装。
- 待确认单独一栏，点头、不要、改一句，都留在这一栏。不要像 ChatGPT 的「别再提」那样只是少说、源头还在。
- 每位助手的记忆互不可见。导出 zip 默认不含记忆。
- 完整提示词在高级页只读，方便核对「它到底看到了什么」（确认稿 4.7）。
- 不读通知、不读其他 App、不做「你离开之后的生活日志」。

油腻通常不是一句台词的问题，是目标函数的问题。小冰优化长期还愿聊，这个可以理解成「别用空话留人」。若优化的是这一场多说几句、或者让人舍不得关，彩蛋、好感度和主动问候都会变味。Clio 的主动问候有硬上限，就是为了这个。

## 4. 放在哪：T3 干活，人味在旁边

T3 Code、以及 Claude Code / Codex / Gemini CLI，负责正事会话里的工具循环。人味不插进那条循环。闲聊模型看到的是性格和记忆；干活模型看到的是任务说明。干完把结果交回闲聊，再由这位助手用自己的语气说给人（确认稿 3.5；技术方案 2.3、2.9）。

四层各管各的：

| 层 | 放哪 | 管什么 | 不管什么 |
|---|---|---|---|
| 提示词 | 大脑里拼，缓存线以上少变 | 基础规则、性格、我的资料、相处偏好、工具说明；线下是置顶和摘要 | 不放走动的钟；不把性格散文塞进 T3 / ACP 的系统提示 |
| 记忆 | 大脑上的 SQLite | 置顶、摘要、待确认；原文仍是会话消息 | 不当授权；不跨助手；不在手机上另存一份真源 |
| 主动消息 | 大脑里一个调度器，跟模型调用分开 | 静音、配额、退避、是否正忙、出网是否可用；过关才生成；先落库 | 不定时空转模型；不在手机后台算「该不该说」 |
| 表现 | 手机（以后还有电脑） | 气泡或纸面、头像、粒子球、人话状态、记忆页 | 不决定记不记、开不开口；不自己调用模型 |

### 数据长什么样

下面是结构说明，不是要提交的代码。

性格，每位助手一份。短身份、行为规则、最多三句例句、说话风格的编号（只影响预览和拆气泡）、相处偏好、头像文件名、改过的时间。基础规则是程序常量，不在这张表里。

我的资料，全局一份。称呼、头像、关于我。所有助手读，只有用户写。

记忆一条：编号、助手编号、层（置顶 / 摘要 / 待确认）、原文、状态（待确认 / 已收下 / 已拒绝）、来源（用户明说 / 用户点头）、来源消息编号、时间。摘要另记它覆盖的时间范围。字数在写入时算好，拼提示词时再卡一次总上限。

一条用户消息上的时间戳，写完即冻结：逻辑日、星期、钟点、可选的间隔。正事会话打上「时间暂停」，不写间隔。重放历史时用当时写下的戳，不用「现在」。

主动消息一条：助手编号、写好的句子、写好的时间、原因（清晨 / 隔了很久 / 以后的天气或日程）、状态（留下 / 已发送 / 已显示 / 被门拦住）。发送失败不生成第二条来替换。

交给干活引擎的任务说明：目标、约束、附件。不含性格散文，不含记忆原文。返回：摘要、要不要人点头、做出的东西。闲聊侧只用摘要说话。

### 接口草图

- `拼提示(会话种类, 助手) → { 稳定前缀, 会变的后缀 }`。只有人改了性格、资料或记忆，稳定前缀才变。
- `给这条消息盖时间(消息, 现在, 上一条的时间, 会话种类) → 前缀`。纯函数，逻辑日和星期都在这里算。
- `提议记住(助手, 句子, 来源消息) → 待确认`。不能直接写置顶或摘要。
- `点头 / 拒绝 / 修改 / 删除(记忆编号)`。删除后，下一次拼提示词就没有它。
- `现在能不能开口(现在, 今天已开口次数, 上次有没有回, 是不是静音, 别的会话是不是正忙, 出网通不通) → 开或不开`。这里不调用模型。
- `写下一句问候(助手) → 落库的那条主动消息`。只有上一关通过才调用。
- `把活交出去(任务说明) → 结果`。对面是 T3 或官方 CLI。人味层不读取它的工具过程，除非用户长按。

手机与大脑之间仍是「命令进来、事件出去」，事件带序号。问候也是一条普通消息事件，带上当初写好的时间。手机重连后按序号补，不在本地重新问模型要一句（技术方案 1.3、2.11）。

### 现成库：哪个能用

第一期的人味不需要新的大库。方案里已经有的 TypeScript、SQLite、`better-sqlite3`（MIT，原生模块，跑在大脑的 Node 上，不能编进 iOS App）、Zod，就够放上面这些表。全文检索用 SQLite 自带的 FTS5（技术方案 2.17）。

| 库 | 许可证 | 能否用在 Node / iOS | 体积与维护 | 建议 |
|---|---|---|---|---|
| `croner@11.1.0` | MIT | 纯 JavaScript，给 Node。与 iOS 无关 | 解包约 222 KB。版本当前，维护正常 | 可有可无。问候只用「下次最早开口时间」一条记录加一个定时器就够。真要 cron 表达式再考虑它 |
| `better-sqlite3@13.2.0` | MIT | Node 原生扩展。iOS 用不上 | 方案 2.16 已选。体积主要是编译出的原生模块 | 记忆和主动消息都放这里 |
| `mem0ai@3.3.1`（及 Python 版 mem0） | Apache-2.0 | Node 包能装。开源部署还要自己的 SQL 和向量库，默认再叫一次模型做抽取。不进 iOS | npm 解包约 4 MB，这只是客户端。向量库和抽取调用另算。仓库约 7 万 star，12 月仍更新 | 第一期不用。自动改写和「点头才记住」冲突。若以后要语义搜索，优先在大脑里加扩展，而不是换一套记忆服务 |
| Letta 服务和客户端 | Apache-2.0 | 要单独跑一套 agent 服务。不进 iOS | 仓库 10 月之后推送变少。它自己的运行时比 Clio 要的厚 | 只学「常驻块 / 只读 / 用到再搜」。不部署 |
| [sqlite-vec](https://github.com/asg017/sqlite-vec) | Apache-2.0 | 作为 SQLite 扩展，有机会装在大脑的 `better-sqlite3` 上。iOS 系统库通常不让这样加载 | 约 8.3k star，最后推送 2026-05-18，维护变慢 | 以后若待确认和原文要按意思搜，再评估。第一期 FTS5 够用 |
| [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) | Apache-2.0 | 官方说明覆盖 iOS、Android 和服务器 | 约 1.7 万 star，12-12 仍更新。声学模型单独下载，常见是几十 MB 起，不能提交进仓库 | 第二期语音再看。第一期不引 |
| AIRI 本体 | MIT | 网页应用，一整套画面和游戏 | 约 5.2 万 star，很活跃，也很大 | 不作为依赖。Live2D 模型协议另算 |
| SillyTavern、Risu、麦麦、AstrBot、Open Minis、DSH、Honcho | AGPL 或 GPL | 不能改编进 Clio | 活跃，见上表 | 只学思路 |

不要为了人味去包一层 Letta 或 Mem0 当「记忆中台」。方案写过：人味记忆没有哪家现成做好，这块要握在自己手里（技术方案开头的决定）。这一圈公开实现支持那句话。能改编的 Apache / MIT 代码，若以后真用到，保留版权声明，并在 README 致谢。

## 5. 给 Clio 的清单

第一版就要有的五件：

1. 性格能打开看、能改。短身份，加上几条「什么情况、怎么说」，再加最多三句例句。选说话风格时，气泡里能预览。基础规则只读。
2. 四层记忆和一页记忆：置顶、摘要、待确认、原文检索。待确认不进提示词。能删、能改、能置顶。没问到不说「我记得」。
3. 时间由程序盖在这一条消息上：逻辑日、星期、钟点，隔得久再加间隔。写完不改。正事会话不加间隔、不追问「怎么才来」。
4. 主动问候有一扇门：次数、夜间、没回就变疏、正忙不打扰。过了门才写一句，先落库。送不出去就按原句、原时间等下次打开。
5. 多位助手各记各的，我的资料共用且只读。闲聊是短气泡，正事是纸面。等待和失败用一句人话，过程长按才看。

以后再做：

- 几张静图表情，用规则切换，标签不出现在正文里。
- 语音合成（sherpa-onnx 一类），仍不把内部标记读出来。实时通话按确认稿仍在第二期。
- 天气、日程触发的那一句，走同一扇门，不新开一条「到点叫醒模型」的路。
- 语义检索（sqlite-vec 或同等物）只放大脑，只搜已经允许进记忆的文本。
- 角色卡导入只取名字、性格、开场白。生成头像按确认稿放第二期。

不要做：

- 不要把性格和记忆写进 T3 或官方 CLI 的干活提示词。
- 不要部署 Letta、Mem0、Honcho 当记忆本体，也不要让模型悄悄改置顶。
- 不要做 Live2D、VRM、桌面宠物、读通知、助手串门。
- 不要做好感度、连续打卡、礼物、离开期间的「生活故事」。
- 不要用「你不理我」「我好想你」填静音。
- 不要为了像在打字，把已经生成的字扣住不显示。
- 不要把几个助手放进同一场互相说话。
- 不要把空形容词清单当成性格。过不了换名、冲突、失误、删句这四下的句子，就删掉。

## 没核对到的

- 没有把这些项目跑起来，星数和许可证以当天 API 为准，文档以当天抓到的页面为准。
- Open-LLM-VTuber 的表情抽取代码没有逐行读，只核对了配置项、README 和那份主动提示词。
- HanaAgent 1.x 的记忆页长什么样，仍然要等使用描述（确认稿 8.8）。公开代码停在 0.450.0。
- `sqlite-vec` 在大脑这台机器上能否加载，没有实测。
- 外部评估 [Playing Games with My Heart](https://arxiv.org/html/2605.08093v2) 只用来提醒「房间和日记会强化装成真人」，不当成产品说明书。
