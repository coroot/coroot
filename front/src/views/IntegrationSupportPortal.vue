<template>
    <div>
        <p style="max-width: 800px">
            Connect Coroot to the {{ support.portal }} to open support tickets right from an application page. Coroot attaches a snapshot of the
            application (inspections, logs, traces, and profiles for the selected time range), so the support engineers see the same picture you do.
        </p>
        <v-alert v-if="readonly" color="primary" outlined text style="max-width: 800px">
            The {{ support.portal }} integration is defined through the config and cannot be modified via the UI.
        </v-alert>
        <v-form v-model="valid" :disabled="readonly" ref="form" style="max-width: 800px">
            <template v-for="f in fields">
                <div :key="f.name + '-label'" class="subtitle-1 mt-3">{{ f.label }}</div>
                <div v-if="f.hint" :key="f.name + '-hint'" class="caption">{{ f.hint }}</div>
                <v-text-field
                    :key="f.name"
                    v-model="form[f.name]"
                    :type="f.type === 'password' ? 'password' : 'text'"
                    :rules="rules(f)"
                    outlined
                    dense
                    hide-details
                    single-line
                />
            </template>

            <v-alert v-if="status" color="green" icon="mdi-check-circle-outline" outlined text class="mt-3" style="white-space: pre-line">
                {{ status }}
            </v-alert>
            <v-alert v-if="error" color="red" icon="mdi-alert-octagon-outline" outlined text class="mt-3">
                {{ error }}
            </v-alert>
            <v-alert v-if="message" color="green" outlined text class="mt-3">
                {{ message }}
            </v-alert>
            <div class="mt-3 d-flex" style="gap: 8px">
                <v-btn color="primary" @click="save" :disabled="readonly || !valid || !changed" :loading="loading">Save</v-btn>
                <v-btn v-if="configured" color="error" outlined @click="disconnect" :disabled="readonly" :loading="loading">Disconnect</v-btn>
            </div>
        </v-form>

        <template v-if="projectId">
            <h2 class="text-h5 mt-10 mb-5">Support tickets</h2>
            <p>
                Tickets created from this project. To create one, open an application and click <b>{{ support.title }}</b
                >.
            </p>
            <SupportTickets :tickets="tickets" @change="getTickets" />
        </template>
    </div>
</template>

<script>
import SupportTickets from '@/components/SupportTickets.vue';

export default {
    props: {
        projectId: String,
    },

    components: { SupportTickets },

    data() {
        return {
            readonly: false,
            fields: [],
            form: {},
            saved: {},
            status: '',
            valid: false,
            loading: false,
            error: '',
            message: '',
            tickets: [],
        };
    },

    mounted() {
        this.get();
        this.getTickets();
    },

    computed: {
        support() {
            return this.$coroot.partner.support;
        },
        changed() {
            return JSON.stringify(this.form) !== JSON.stringify(this.saved);
        },
        configured() {
            return this.fields.some((f) => f.type === 'password' && this.saved[f.name]);
        },
    },

    methods: {
        rules(f) {
            const rules = [];
            if (f.required) {
                rules.push(this.$validators.notEmpty);
            }
            if (f.type === 'url') {
                rules.push(this.$validators.isUrl);
            }
            return rules;
        },
        get() {
            this.loading = true;
            this.error = '';
            this.$api.supportPortal(null, (data, error) => {
                this.loading = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.readonly = !!data.readonly;
                this.fields = data.fields || [];
                const form = {};
                this.fields.forEach((f) => {
                    form[f.name] = data[f.name] || '';
                });
                this.form = form;
                this.saved = { ...form };
                this.status = data.status || '';
                this.error = data.error || '';
            });
        },
        post(form, message) {
            this.loading = true;
            this.error = '';
            this.message = '';
            this.$api.supportPortal(form, (data, error) => {
                this.loading = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.message = message;
                setTimeout(() => {
                    this.message = '';
                }, 3000);
                this.get();
            });
        },
        save() {
            this.post({ ...this.form }, 'Settings were successfully updated.');
        },
        disconnect() {
            const form = {};
            this.fields.forEach((f) => {
                form[f.name] = f.type === 'password' ? '' : this.form[f.name];
            });
            this.post(form, 'The integration has been disconnected.');
        },
        getTickets() {
            if (!this.projectId) {
                return;
            }
            this.$api.supportTickets(null, null, (data, error) => {
                if (error) {
                    return;
                }
                this.tickets = data.tickets || [];
            });
        },
    },
};
</script>
