<template>
    <div>
        <v-btn small outlined color="primary" @click="open">
            <v-icon small left>mdi-lifebuoy</v-icon>
            {{ support.title }}
            <v-chip v-if="tickets.length" x-small label class="ml-2 px-1">{{ tickets.length }}</v-chip>
        </v-btn>

        <v-dialog v-model="dialog" max-width="1000">
            <v-card class="pa-5">
                <div class="d-flex align-center font-weight-medium mb-4">
                    {{ support.title }}: {{ $utils.appId(appId).name }}
                    <v-spacer />
                    <v-btn icon @click="dialog = false"><v-icon>mdi-close</v-icon></v-btn>
                </div>

                <v-alert v-if="!loading && !configured" color="primary" outlined text>
                    The {{ support.portal }} integration is not configured: download the snapshot, then create the ticket in the portal yourself using
                    the suggested fields and attach the snapshot.
                    <router-link :to="{ name: 'project_settings', params: { tab: 'support' } }">Configure the integration</router-link>
                    to create tickets from Coroot.
                </v-alert>

                <template v-if="tickets.length">
                    <div class="subtitle-1">Tickets for this application</div>
                    <SupportTickets :tickets="tickets" hideApp class="mb-5" @change="getTickets" />
                    <v-btn v-if="!showForm" color="primary" @click="newTicket">New ticket</v-btn>
                </template>

                <v-form v-if="showForm" ref="form" :disabled="submitting || loading">
                    <div class="subtitle-1">New ticket</div>
                    <div class="caption mb-2">
                        Coroot attaches a snapshot of this application for
                        <b v-if="range">{{ format(range.from) }} – {{ format(range.to) }}</b>
                        <b v-else>the selected time range</b>. To send a different period, close this dialog and change the time range. To see what
                        the support team will get before sending anything, review the snapshot.
                    </div>

                    <v-progress-linear v-if="loading" indeterminate class="mb-3" />

                    <v-select
                        v-if="templates.length"
                        v-model="template"
                        :items="templates"
                        item-text="name"
                        item-value="id"
                        label="Problem type"
                        outlined
                        dense
                        hide-details
                        :menu-props="{ offsetY: true }"
                        class="mt-3"
                        @change="applyTemplate"
                    />

                    <div v-for="(g, i) in groups" :key="i" :class="{ fields: g.type === 'grid', checks: g.type === 'checks' }" class="mt-3">
                        <template v-for="f in g.fields">
                            <v-select
                                v-if="f.type === 'select'"
                                :key="f.name"
                                v-model="form[f.name]"
                                :items="options(f)"
                                item-text="text"
                                item-value="value"
                                :label="label(f)"
                                :rules="rules(f)"
                                :disabled="!!f.parent && !options(f).length"
                                :no-data-text="f.no_data || 'No data available'"
                                :clearable="!f.required"
                                outlined
                                dense
                                hide-details
                                :menu-props="{ offsetY: true }"
                                @change="changed(f)"
                            />
                            <v-checkbox v-else-if="f.type === 'checkbox'" :key="f.name" v-model="form[f.name]" :label="label(f)" dense hide-details />
                            <v-textarea
                                v-else-if="f.type === 'textarea'"
                                :key="f.name"
                                v-model="form[f.name]"
                                :label="label(f)"
                                :rules="rules(f)"
                                :hint="hint(f)"
                                :persistent-hint="!!hint(f)"
                                :hide-details="!hint(f)"
                                :rows="f.rows || 2"
                                :auto-grow="!f.mono"
                                :class="{ mono: f.mono }"
                                outlined
                                dense
                            />
                            <v-text-field
                                v-else
                                :key="f.name"
                                v-model="form[f.name]"
                                :label="label(f)"
                                :rules="rules(f)"
                                :hint="hint(f)"
                                :persistent-hint="!!hint(f)"
                                :hide-details="!hint(f)"
                                outlined
                                dense
                            />
                        </template>
                    </div>

                    <div class="subtitle-1 mt-3">Include in the snapshot</div>
                    <div class="caption">
                        Inspections and metrics of this application and its nodes are always included. The data below can contain query texts, log
                        messages, and request attributes.
                    </div>
                    <div class="checks">
                        <v-checkbox v-model="include.logs" label="Logs" dense hide-details />
                        <v-checkbox v-model="include.profiles" label="Profiles" dense hide-details />
                        <v-checkbox v-model="include.traces" label="Traces" dense hide-details />
                        <v-checkbox v-model="include.rca" label="Root cause analysis" dense hide-details />
                    </div>

                    <v-alert v-if="error" color="red" icon="mdi-alert-octagon-outline" outlined text class="mt-4 mb-0">
                        {{ error }}
                    </v-alert>

                    <div class="d-flex mt-4" style="gap: 8px">
                        <v-btn color="primary" :disabled="loading || !configured" :loading="submitting" @click="submit"> Create ticket </v-btn>
                        <v-btn outlined color="primary" :disabled="loading || !range" @click="review">Review snapshot</v-btn>
                        <v-btn outlined color="primary" :disabled="loading || !range" :loading="downloading" @click="download"
                            >Download snapshot</v-btn
                        >
                    </div>
                    <div v-if="downloading" class="caption mt-2">
                        Collecting the snapshot, this can take a minute: the file is downloaded when it's ready.
                    </div>
                    <div v-else class="caption mt-2">The snapshot is collected when you open or download it, which can take a minute.</div>
                </v-form>
            </v-card>
        </v-dialog>
    </div>
</template>

<script>
import SupportTickets from '@/components/SupportTickets.vue';

const pollInterval = 2000;

export default {
    props: {
        appId: String,
    },

    components: { SupportTickets },

    data() {
        return {
            dialog: false,
            loading: false,
            submitting: false,
            downloading: false,
            error: '',
            configured: false,
            showForm: false,
            tickets: [],
            templates: [],
            template: '',
            hints: {},
            fields: [],
            range: null,
            form: {},
            include: { logs: true, profiles: true, traces: true, rca: true },
            timer: null,
        };
    },

    computed: {
        support() {
            return this.$coroot.partner.support;
        },
        inProgress() {
            return this.tickets.some((t) => ['pending', 'sending'].includes(t.status));
        },
        groups() {
            const res = [];
            this.fields
                .filter((f) => !f.show_if || f.show_if.some((c) => String(this.form[c.parent]) === c.value))
                .forEach((f) => {
                    const type = f.type === 'checkbox' ? 'checks' : f.type === 'textarea' || f.wide ? 'wide' : 'grid';
                    const last = res[res.length - 1];
                    if (last && last.type === type && type !== 'wide') {
                        last.fields.push(f);
                    } else {
                        res.push({ type, fields: [f] });
                    }
                });
            return res;
        },
    },

    mounted() {
        this.getTickets();
    },

    beforeDestroy() {
        clearTimeout(this.timer);
    },

    watch: {
        appId() {
            this.tickets = [];
            this.getTickets();
        },
    },

    methods: {
        emptyForm() {
            const form = {};
            this.fields.forEach((f) => {
                form[f.name] = f.type === 'checkbox' ? false : '';
            });
            return form;
        },
        options(f) {
            const options = f.options || [];
            return f.parent ? options.filter((o) => o.parent === this.form[f.parent]) : options;
        },
        label(f) {
            return f.required && f.type !== 'checkbox' ? f.label + ' *' : f.label;
        },
        rules(f) {
            return f.required && !(f.parent && !this.options(f).length) ? [this.$validators.notEmpty] : [];
        },
        hint(f) {
            return this.hints[f.name] || f.hint || '';
        },
        changed(f) {
            this.fields.filter((c) => c.parent === f.name).forEach((c) => (this.form[c.name] = ''));
        },
        open() {
            this.dialog = true;
            this.error = '';
            this.showForm = !this.tickets.length;
            this.getTickets();
            if (this.showForm) {
                this.getTemplates();
            }
        },
        newTicket() {
            this.form = this.emptyForm();
            this.template = '';
            this.hints = {};
            this.error = '';
            this.showForm = true;
            this.getTemplates();
        },
        getTickets() {
            clearTimeout(this.timer);
            this.$api.supportTickets(this.appId, null, (data, error) => {
                if (error) {
                    return;
                }
                this.configured = data.configured;
                this.tickets = data.tickets || [];
                if (!this.tickets.length && this.dialog && !this.showForm) {
                    this.newTicket();
                }
                if (this.inProgress) {
                    this.timer = setTimeout(this.getTickets, pollInterval);
                }
            });
        },
        getTemplates() {
            this.loading = true;
            this.error = '';
            this.$api.supportTemplates(this.appId, (data, error) => {
                this.loading = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.range = { from: data.from, to: data.to };
                this.configured = data.configured;
                this.fields = data.fields || [];
                this.templates = data.templates || [];
                this.form = { ...this.emptyForm(), ...data.defaults };
                this.fields.forEach((f) => {
                    if (f.required && f.type === 'select' && !this.form[f.name] && this.options(f).length === 1) {
                        this.form[f.name] = this.options(f)[0].value;
                    }
                });
                if (this.templates.length) {
                    this.template = this.templates[0].id;
                    this.applyTemplate();
                }
            });
        },
        applyTemplate() {
            const t = this.templates.find((t) => t.id === this.template);
            if (!t) {
                return;
            }
            Object.assign(this.form, t.fields || {});
            this.hints = t.hints || {};
        },
        submit() {
            this.error = '';
            if (!this.$refs.form.validate()) {
                this.error = 'Please fill in the highlighted fields.';
                return;
            }
            this.submitting = true;
            const { from, to } = this.$route.query;
            const range = this.range ? { from: String(this.range.from), to: String(this.range.to) } : { from, to };
            const form = { application_id: this.appId, ...range, fields: this.form, include: this.include };
            this.$api.supportTickets(this.appId, form, (data, error) => {
                this.submitting = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.showForm = false;
                this.getTickets();
            });
        },
        subject() {
            this.error = '';
            const f = this.fields.find((f) => f.title);
            const subject = f ? (this.form[f.name] || '').trim() : '';
            if (!subject) {
                this.error = 'Please fill in the subject.';
            }
            return subject;
        },
        review() {
            const subject = this.subject();
            if (!subject) {
                return;
            }
            const req = {
                project: this.$route.params.projectId,
                app: this.appId,
                from: this.range.from,
                to: this.range.to,
                include: this.include,
                subject,
            };
            const route = this.$router.resolve({
                name: 'overview',
                params: { projectId: this.$utils.snapshotPreviewId(req), view: 'applications', id: this.appId, report: undefined },
                query: { from: this.range.from, to: this.range.to },
            });
            window.open(route.href, '_blank');
        },
        download() {
            const subject = this.subject();
            if (!subject) {
                return;
            }
            const params = { app: this.appId, from: this.range.from, to: this.range.to, include: JSON.stringify(this.include), subject };
            this.downloading = true;
            this.$api.downloadSupportSnapshot(params, (error) => {
                this.downloading = false;
                this.error = error;
            });
        },
        format(ts) {
            return this.$format.date(ts, '{MMM} {DD}, {HH}:{mm}');
        },
    },
};
</script>

<style scoped>
.fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 12px;
}
.checks {
    display: flex;
    flex-wrap: wrap;
    column-gap: 24px;
}
.mono:deep(textarea) {
    font-family: monospace;
    font-size: 13px;
    line-height: 1.4;
}
</style>
