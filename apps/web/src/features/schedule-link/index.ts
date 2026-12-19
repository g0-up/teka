// Public surface of the schedule-link feature. The roster feature mounts the
// owner card on the class page; routes.tsx stays a separate entry so the
// router can mount the public page without pulling it into every chunk.
export { ClassScheduleLinkCard } from "./components/class-schedule-link-card";
export { scheduleLinkRoutes } from "./routes";
