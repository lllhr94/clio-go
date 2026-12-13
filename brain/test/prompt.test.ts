import { expect, it } from "vitest";
import { explicitMemory, extractFacts } from "../src/memory.ts";
import { MEMORY_ITEM_BYTES, MEMORY_TOTAL_BYTES, systemPrompt, userTimePrefix } from "../src/prompt.ts";

it("keeps confirmation data quoted and caps each memory and the whole list by UTF-8 bytes", () => {
  const profile = { identity: "身份", persona: "性格" };
  const overlong = "长".repeat(MEMORY_ITEM_BYTES);
  const prompt = systemPrompt(profile, [overlong, "不改写\n分行", ...Array.from({ length: 30 }, (_, index) => `${index}${"猫".repeat(100)}`)]);
  const heading = "已确认记忆：\n";
  const body = prompt.slice(prompt.indexOf(heading) + heading.length);
  expect(body).toContain(JSON.stringify("不改写\n分行"));
  expect(body).not.toContain(overlong);
  expect(Buffer.byteLength(body)).toBeLessThanOrEqual(MEMORY_TOTAL_BYTES);
  for (const line of body.trimEnd().split("\n")) {
    expect(Buffer.byteLength(line)).toBeLessThan(MEMORY_ITEM_BYTES);
  }
});

it("formats local clock and elapsed time with stable historical inputs", () => {
  expect(userTimePrefix(0, undefined, "Asia/Shanghai")).toBe("[1970-01-01 周四 08:00] ");
  const now = Date.parse("2026-12-13T10:15:00Z");
  expect(userTimePrefix(now, now - 500, "Asia/Shanghai")).toBe("[2026-12-13 周日 18:15] ");
  expect(userTimePrefix(now, now - 3 * 3_600_000, "Asia/Shanghai")).toContain("距上次聊天已过 3 小时");
  expect(userTimePrefix(now, now - 3 * 86_400_000, "Asia/Shanghai")).toContain("距上次聊天已过 3 天");
});

it("accepts explicit remember instructions and verifies candidate quotes against the user message", () => {
  expect(explicitMemory("请记住：我不喝咖啡")).toBe("我不喝咖啡");
  expect(explicitMemory("记住我喜欢蓝色")).toBe("我喜欢蓝色");
  for (const conversation of ["记住了吗？", "你记住了没？", "别记住这个", "「记住：……」是例子"]) {
    expect(explicitMemory(conversation)).toBeUndefined();
  }
  expect(extractFacts('{"facts":["我不喝咖啡","我喜欢蓝色","我不喝咖啡"]}', "我不喝咖啡。", undefined))
    .toEqual(["我不喝咖啡"]);
  expect(extractFacts('{"facts":["我不喝咖啡"]}', "记住：我不喝咖啡", "我不喝咖啡")).toEqual([]);
});
