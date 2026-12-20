// Public surface of the group-notice feature: the class's Zalo group, the
// tuition notice templates and the send into the group. The roster, tuition,
// center and collections features mount these; this feature imports none of
// them (only `zalo`), so the owner check arrives as a prop.
export { CenterGroupNoticeSection } from "./components/center-group-notice-section";
export { ClassGroupNoticeTemplateCard } from "./components/class-group-notice-template-card";
export { ClassZaloGroupCard } from "./components/class-zalo-group-card";
export { GroupNoticeSendAction } from "./components/group-notice-send-action";
