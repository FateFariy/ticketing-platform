package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	domaintools "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	runnerAgentName        = "ticket_assistant" // 运行器内部智能体名称
	runnerAgentDescription = "演出票务平台的搜索推荐助手"    // 运行器内部智能体描述
)

// EinoRunnerConfig 单轮运行器配置
type EinoRunnerConfig struct {
	Model       model.BaseModel[*schema.Message] // 经治理链包装后的对话模型
	Instruction string                           // 基础系统指令，构造期写入智能体
	MaxStep     int                              // 单轮最大推理步数，<=0 取缺省值
	Tools       []tool.BaseTool                  // 工具集合，构造期装配，可为空
	NewId       func() string                    // 消息标识生成器，可为 nil
}

// EinoRunner 基于 eino ADK 的单轮运行器：构造期装配智能体与 Runner，每轮只驱动事件映射
type EinoRunner struct {
	runner  *adk.Runner
	maxStep int
	newId   func() string
}

var _ adapter.AgentRunner = (*EinoRunner)(nil)

// options 单轮运行器可选装配项
type options struct {
	tools []tool.BaseTool // WithTools 转换后的 eino 工具，构造期追加在 cfg.Tools 之后
}

// WithTools 把领域工具转换为 eino 工具并入运行器；同 I/O 多个一次传，不同 I/O 多次调用。
// 转换发生在装配期，NewBridgeTool 失败（入参 Schema 非法）直接 panic，不进入运行期。
func WithTools[I any, O any](list ...domaintools.Tool[I, O]) common.Option {
	return common.WrapImplSpecificOptFn(func(o *options) {
		if len(list) == 0 {
			return
		}
		if o.tools == nil {
			o.tools = make([]tool.BaseTool, 0, len(list))
		}
		for _, t := range list {
			bridged, err := NewBridgeTool[I, O](t)
			if err != nil {
				panic(fmt.Errorf("assistant: 转换领域工具失败: %w", err))
			}
			o.tools = append(o.tools, bridged)
		}
	})
}

// NewEinoRunner 构造单轮运行器：智能体与 Runner 各建一次，供并发轮次复用
func NewEinoRunner(cfg *EinoRunnerConfig, opts ...common.Option) (*EinoRunner, error) {
	if cfg == nil || cfg.Model == nil {
		return nil, errors.New("assistant: 运行器依赖模型不能为空")
	}
	newId := cfg.NewId
	if newId == nil {
		newId = utils.GenerateUUIDWithoutHyphen
	}
	opt := common.GetImplSpecificOptions(&options{}, opts...)
	tools := make([]tool.BaseTool, 0, len(cfg.Tools)+len(opt.tools))
	tools = append(tools, cfg.Tools...)
	tools = append(tools, opt.tools...)
	chatAgent, err := adk.NewChatModelAgent(context.Background(), &adk.ChatModelAgentConfig{
		Name:          runnerAgentName,
		Description:   runnerAgentDescription,
		Instruction:   cfg.Instruction,
		Model:         cfg.Model,
		ToolsConfig:   adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools}},
		Handlers:      []adk.ChatModelAgentMiddleware{&memoryInjectMiddleware{}},
		MaxIterations: cfg.MaxStep,
	})
	if err != nil {
		return nil, fmt.Errorf("构造模型智能体: %w", err)
	}
	runner := adk.NewRunner(context.Background(), adk.RunnerConfig{Agent: chatAgent, EnableStreaming: true})
	return &EinoRunner{runner: runner, maxStep: cfg.MaxStep, newId: newId}, nil
}

// AgentRun 执行一轮生成：推理与工具交替推进，事件经映射器推流，步数触顶按正常结束返回
func (r *EinoRunner) AgentRun(ctx context.Context, in *vo.RunInput, emit adapter.Emitter) (*vo.RunResult, error) {
	if in == nil {
		return nil, errors.New("assistant: 运行入参不能为空")
	}
	if emit == nil {
		return nil, errors.New("assistant: 事件发射口不能为空")
	}

	gate := newToolFrameGate(emit)
	block := adapter.WithWorkingMemoryBlock(adapter.WithEmitter(ctx, gate), formatWorkingMemoryBlock(in.WorkingMemory))
	genCtx := adapter.WithMemoryBlock(block, in.MemoryBlock)

	mapper := newEventMapper(gate, r.newId())
	iterator := r.runner.Run(genCtx, messagesOf(in))

	steps, runErr := r.consume(genCtx, iterator, mapper)
	if runErr != nil {
		return nil, runErr
	}
	if err := mapper.Close(genCtx); err != nil {
		return nil, err
	}
	return &vo.RunResult{FinalText: mapper.Text(), Steps: steps}, nil
}

// consume 消费智能体事件流：计数模型步、逐帧映射，步数触顶按正常结束收敛
func (r *EinoRunner) consume(ctx context.Context, iterator *adk.AsyncIterator[*adk.AgentEvent], mapper *eventMapper) (int32, error) {
	var steps int32
	for {
		event, ok := iterator.Next()
		if !ok {
			return steps, nil
		}
		if event.Err != nil {
			if errors.Is(event.Err, adk.ErrExceedMaxIterations) {
				logx.Errorf("assistant: 单轮步数达到上限 %d，按完成收口", r.maxStep)
				return steps, nil
			}
			return steps, event.Err
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		output := event.Output.MessageOutput
		if output.Role != schema.Assistant {
			continue
		}
		steps++
		if err := r.consumeModelOutput(ctx, output, mapper); err != nil {
			return steps, err
		}
		if err := mapper.FinishStep(ctx); err != nil {
			return steps, err
		}
	}
}

// consumeModelOutput 消费单个模型步的输出：流式逐帧映射，非流式按整条消息映射
func (r *EinoRunner) consumeModelOutput(ctx context.Context, output *adk.MessageVariant, mapper *eventMapper) error {
	if output.IsStreaming {
		stream := output.MessageStream
		if stream == nil {
			return nil
		}
		defer stream.Close()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			chunk, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			if chunk == nil {
				continue
			}
			if err := mapper.TextDelta(ctx, chunk.Content); err != nil {
				return err
			}
			for i := range chunk.ToolCalls {
				if err := mapper.ToolCallDelta(ctx, &chunk.ToolCalls[i]); err != nil {
					return err
				}
			}
		}
	}
	if output.Message == nil {
		return nil
	}
	if err := mapper.TextDelta(ctx, output.Message.Content); err != nil {
		return err
	}
	for i := range output.Message.ToolCalls {
		if err := mapper.ToolCallDelta(ctx, &output.Message.ToolCalls[i]); err != nil {
			return err
		}
	}
	return nil
}

// formatWorkingMemoryBlock 把工作记忆格式化为结构化系统块：包含上次生效条件、显式不限维度与已检索节目 ID，
// 明确标注上一轮生效条件仅供参考，以本轮用户最新表达为准；无快照时返回空串
func formatWorkingMemoryBlock(workingMemory *vo.WorkingMemory) string {
	if workingMemory == nil {
		return ""
	}
	spec, err := json.Marshal(workingMemory.Spec)
	if err != nil {
		return ""
	}
	unrestrictedKinds, _ := json.Marshal(utils.NonNil(workingMemory.Spec.UnrestrictedKinds))
	searchedProgramIds, _ := json.Marshal(utils.NonNil(workingMemory.SearchedProgramIds))
	return fmt.Sprintf("【会话工作记忆】上一轮生效条件仅供参考，以本轮用户最新表达为准\n"+
		"- 上次生效条件：%s\n"+
		"- unrestrictedKinds：%s\n"+
		"- searchedProgramIds：%s",
		string(spec), string(unrestrictedKinds), string(searchedProgramIds))
}

// messagesOf 把带 UTC+8 时间标注的历史问答与本轮发言转换为模型输入消息
func messagesOf(in *vo.RunInput) []adk.Message {
	messages := make([]adk.Message, 0, len(in.History)*2+1)
	for _, pair := range in.History {
		user := pair.User
		if pair.CreatedAt != "" {
			user = fmt.Sprintf("[%s] %s", pair.CreatedAt, user)
		}
		messages = append(messages, schema.UserMessage(user), schema.AssistantMessage(pair.Assistant, nil))
	}
	return append(messages, schema.UserMessage(in.Message))
}
